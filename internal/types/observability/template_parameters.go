package observability

import "fmt"

type TemplateParameter interface {
	String() string
}

type defaultTemplateParameter struct {
	Key   string
	Value any
}

func (dtp *defaultTemplateParameter) String() string {
	return fmt.Sprintf("%s=%v", dtp.Key, dtp.Value)
}

func WithURL(url string) TemplateParameter {
	return &defaultTemplateParameter{
		Key:   "URL",
		Value: url,
	}
}

func WithSecret(secretName string) TemplateParameter {
	return &defaultTemplateParameter{
		Key:   "SECRET_NAME",
		Value: secretName,
	}
}

func WithIndex(indexName string) TemplateParameter {
	return &defaultTemplateParameter{
		Key:   "INDEX",
		Value: indexName,
	}
}
func SkipVerify() TemplateParameter {
	return &defaultTemplateParameter{
		Key:   "SKIP_VERIFY",
		Value: true,
	}
}
