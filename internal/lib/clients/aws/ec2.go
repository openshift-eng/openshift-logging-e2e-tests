package aws

import "github.com/aws/aws-sdk-go-v2/service/ec2"

// EC2 returns an EC2 client.
func (f *ClientFactory) EC2() *ec2.Client {
	return ec2.NewFromConfig(f.Config)
}
