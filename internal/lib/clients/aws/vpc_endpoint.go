package aws

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	exutil "github.com/openshift/origin/test/extended/util"
	"k8s.io/apimachinery/pkg/util/wait"
	e2e "k8s.io/kubernetes/test/e2e/framework"
)

// S3VPCEndpoint manages the lifecycle of an S3 interface VPC endpoint used in tests.
type S3VPCEndpoint struct {
	client     *ec2.Client
	InfraName  string
	endpointID string
	URL        string // full HTTPS URL ready to use as the Loki storage endpoint
}

// Setup creates the S3 interface VPC endpoint, associates the private subnet, opens TCP 443
// from the VPC CIDR on the endpoint's security group, and populates endpointID and URL.
// URL is the base endpoint (no bucket prefix) for use in the LokiStack storage secret's
// endpoint field, e.g. https://vpce-id.s3.region.vpce.amazonaws.com
func (v *S3VPCEndpoint) Setup(oc *exutil.CLI) error {
	if v.InfraName == "" {
		return fmt.Errorf("InfraName must be set before calling Setup")
	}
	ctx := context.Background()
	cred, err := Credentials(oc)
	if err != nil {
		return fmt.Errorf("no AWS credentials: %w", err)
	}
	factory, err := NewClientFactory(ctx, cred)
	if err != nil {
		return fmt.Errorf("failed to create AWS client factory: %w", err)
	}
	v.client = factory.EC2()
	region := cred.Region

	// Get VPC ID by infrastructure name tag.
	vpcsOut, err := v.client.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{
		Filters: []ec2types.Filter{
			{Name: aws.String("tag:Name"), Values: []string{v.InfraName + "-vpc"}},
		},
	})
	if err != nil || len(vpcsOut.Vpcs) == 0 {
		return fmt.Errorf("failed to find VPC for infra %s: %w", v.InfraName, err)
	}
	vpcID := aws.ToString(vpcsOut.Vpcs[0].VpcId)
	vpcCIDR := aws.ToString(vpcsOut.Vpcs[0].CidrBlock)

	// Get private subnet ID.
	subnetsOut, err := v.client.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{
		Filters: []ec2types.Filter{
			{Name: aws.String("tag:Name"), Values: []string{v.InfraName + "-subnet-private-" + region + "a"}},
		},
	})
	if err != nil || len(subnetsOut.Subnets) == 0 {
		return fmt.Errorf("failed to find private subnet for infra %s: %w", v.InfraName, err)
	}
	subnetID := aws.ToString(subnetsOut.Subnets[0].SubnetId)

	// Create the S3 interface VPC endpoint.
	createOut, err := v.client.CreateVpcEndpoint(ctx, &ec2.CreateVpcEndpointInput{
		VpcId:           aws.String(vpcID),
		ServiceName:     aws.String("com.amazonaws." + region + ".s3"),
		VpcEndpointType: ec2types.VpcEndpointTypeInterface,
	})
	if err != nil {
		return fmt.Errorf("failed to create VPC endpoint: %w", err)
	}
	v.endpointID = aws.ToString(createOut.VpcEndpoint.VpcEndpointId)

	// Associate the private subnet.
	if _, err = v.client.ModifyVpcEndpoint(ctx, &ec2.ModifyVpcEndpointInput{
		VpcEndpointId: aws.String(v.endpointID),
		AddSubnetIds:  []string{subnetID},
	}); err != nil {
		return fmt.Errorf("failed to associate subnet with VPC endpoint %s: %w", v.endpointID, err)
	}

	// Wait for the endpoint to reach available state before reading DNS entries.
	// DNS resolution is not ready until the endpoint is fully provisioned.
	// The API returns lowercase state strings (e.g. "pending"), so compare case-insensitively.
	var ep ec2types.VpcEndpoint
	if pollErr := wait.PollUntilContextTimeout(ctx, 10*time.Second, 5*time.Minute, true, func(context.Context) (bool, error) {
		descOut, descErr := v.client.DescribeVpcEndpoints(ctx, &ec2.DescribeVpcEndpointsInput{
			VpcEndpointIds: []string{v.endpointID},
		})
		if descErr != nil || len(descOut.VpcEndpoints) == 0 {
			return false, fmt.Errorf("failed to describe VPC endpoint %s: %w", v.endpointID, descErr)
		}
		ep = descOut.VpcEndpoints[0]
		state := strings.ToLower(string(ep.State))
		if state == "available" {
			return true, nil
		}
		if state == "failed" || state == "rejected" || state == "deleted" || state == "expired" {
			return false, fmt.Errorf("VPC endpoint %s reached terminal state: %s", v.endpointID, ep.State)
		}
		e2e.Logf("VPC endpoint %s is %s, waiting...", v.endpointID, ep.State)
		return false, nil
	}); pollErr != nil {
		return fmt.Errorf("VPC endpoint %s did not reach available state: %w", v.endpointID, pollErr)
	}
	// AWS S3 interface endpoints return only wildcard DNS entries: *.vpce-id.s3.region.vpce.amazonaws.com.
	// Strip the "*." prefix to obtain the base endpoint URL that LokiStack's storage secret expects.
	// The bucket name is stored separately in the secret's bucketnames field.
	var wildcardDomain string
	for _, entry := range ep.DnsEntries {
		name := aws.ToString(entry.DnsName)
		if strings.HasPrefix(name, "*.") {
			wildcardDomain = name
			break
		}
	}
	if wildcardDomain == "" {
		return fmt.Errorf("VPC endpoint %s has no wildcard DNS entry", v.endpointID)
	}
	// LokiStack validates the endpoint against https://bucket.vpce-id.s3.region.vpce.amazonaws.com.
	// Use the literal prefix "bucket" (not the actual bucket name) as required by that format.
	v.URL = "https://bucket." + strings.TrimPrefix(wildcardDomain, "*.")

	// Open TCP 443 from the VPC CIDR on the endpoint's security group.
	if len(ep.Groups) > 0 {
		sgID := aws.ToString(ep.Groups[0].GroupId)
		if _, sgErr := v.client.AuthorizeSecurityGroupIngress(ctx, &ec2.AuthorizeSecurityGroupIngressInput{
			GroupId: aws.String(sgID),
			IpPermissions: []ec2types.IpPermission{
				{
					IpProtocol: aws.String("tcp"),
					FromPort:   aws.Int32(443),
					ToPort:     aws.Int32(443),
					IpRanges:   []ec2types.IpRange{{CidrIp: aws.String(vpcCIDR)}},
				},
			},
		}); sgErr != nil {
			e2e.Logf("Warning: failed to authorize security group ingress for VPC endpoint %s: %v", v.endpointID, sgErr)
		}
	}

	e2e.Logf("Created S3 VPC endpoint %s: %s", v.endpointID, v.URL)
	return nil
}

// Cleanup removes the VPC endpoint created by Setup. Intended to be called in a defer.
func (v *S3VPCEndpoint) Cleanup() {
	if v.endpointID == "" {
		return
	}
	if _, err := v.client.DeleteVpcEndpoints(context.Background(), &ec2.DeleteVpcEndpointsInput{
		VpcEndpointIds: []string{v.endpointID},
	}); err != nil {
		e2e.Logf("Warning: failed to delete VPC endpoint %s: %v", v.endpointID, err)
	}
}
