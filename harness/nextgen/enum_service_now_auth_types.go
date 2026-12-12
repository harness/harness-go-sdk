package nextgen

type ServiceNowAuthType string

var ServiceNowAuthTypes = struct {
	ServiceNowUserNamePassword ServiceNowAuthType
	ServiceNowAdfs             ServiceNowAuthType
	ServiceNowRefreshToken     ServiceNowAuthType
	ServiceNowJWTBearer        ServiceNowAuthType
}{
	ServiceNowUserNamePassword: "UsernamePassword",
	ServiceNowAdfs:             "AdfsClientCredentialsWithCertificate",
	ServiceNowRefreshToken:     "RefreshTokenGrantType",
	ServiceNowJWTBearer:        "JWTBearer",
}

var ServiceNowAuthTypeValues = []string{
	ServiceNowAuthTypes.ServiceNowUserNamePassword.String(),
	ServiceNowAuthTypes.ServiceNowAdfs.String(),
	ServiceNowAuthTypes.ServiceNowRefreshToken.String(),
	ServiceNowAuthTypes.ServiceNowJWTBearer.String(),
}

func (e ServiceNowAuthType) String() string {
	return string(e)
}
