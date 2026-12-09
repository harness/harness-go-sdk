# {{classname}}

All URIs are relative to */gateway/code/api/v1*

Method | HTTP request | Description
------------- | ------------- | -------------
[**SpaceRuleAdd**](RulesApi.md#SpaceRuleAdd) | **Post** /rules | Add acc/org/proj protection rule
[**SpaceRuleDelete**](RulesApi.md#SpaceRuleDelete) | **Delete** /rules/{rule_identifier} | Delete acc/org/proj protection rule
[**SpaceRuleGet**](RulesApi.md#SpaceRuleGet) | **Get** /rules/{rule_identifier} | Get acc/org/proj protection rule
[**SpaceRuleList**](RulesApi.md#SpaceRuleList) | **Get** /rules | List acc/org/proj protection rules
[**SpaceRuleUpdate**](RulesApi.md#SpaceRuleUpdate) | **Patch** /rules/{rule_identifier} | Update acc/org/proj protection rule

# **SpaceRuleAdd**
> OpenapiRule SpaceRuleAdd(ctx, accountIdentifier, optional)
Add acc/org/proj protection rule

### Required Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
  **accountIdentifier** | **string**| Account Identifier for the Entity. |
 **optional** | ***RulesApiSpaceRuleAddOpts** | optional parameters | nil if no parameters

### Optional Parameters
Optional parameters are passed through a pointer to a RulesApiSpaceRuleAddOpts struct
Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------

 **body** | [**optional.Interface of RulesBody**](RulesBody.md)|  |
 **orgIdentifier** | **optional.**| Organization Identifier for the Entity. |
 **projectIdentifier** | **optional.**| Project Identifier for the Entity. |

### Return type

[**OpenapiRule**](OpenapiRule.md)

### Authorization

[bearerAuth](../README.md#bearerAuth), [x-api-key](../README.md#x-api-key)

### HTTP request headers

 - **Content-Type**: application/json
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **SpaceRuleDelete**
> SpaceRuleDelete(ctx, accountIdentifier, ruleIdentifier, optional)
Delete acc/org/proj protection rule

### Required Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
  **accountIdentifier** | **string**| Account Identifier for the Entity. |
  **ruleIdentifier** | **string**|  |
 **optional** | ***RulesApiSpaceRuleDeleteOpts** | optional parameters | nil if no parameters

### Optional Parameters
Optional parameters are passed through a pointer to a RulesApiSpaceRuleDeleteOpts struct
Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------


 **orgIdentifier** | **optional.String**| Organization Identifier for the Entity. |
 **projectIdentifier** | **optional.String**| Project Identifier for the Entity. |

### Return type

 (empty response body)

### Authorization

[bearerAuth](../README.md#bearerAuth), [x-api-key](../README.md#x-api-key)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **SpaceRuleGet**
> OpenapiRule SpaceRuleGet(ctx, accountIdentifier, ruleIdentifier, optional)
Get acc/org/proj protection rule

### Required Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
  **accountIdentifier** | **string**| Account Identifier for the Entity. |
  **ruleIdentifier** | **string**|  |
 **optional** | ***RulesApiSpaceRuleGetOpts** | optional parameters | nil if no parameters

### Optional Parameters
Optional parameters are passed through a pointer to a RulesApiSpaceRuleGetOpts struct
Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------


 **orgIdentifier** | **optional.String**| Organization Identifier for the Entity. |
 **projectIdentifier** | **optional.String**| Project Identifier for the Entity. |

### Return type

[**OpenapiRule**](OpenapiRule.md)

### Authorization

[bearerAuth](../README.md#bearerAuth), [x-api-key](../README.md#x-api-key)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **SpaceRuleList**
> []OpenapiRule SpaceRuleList(ctx, accountIdentifier, optional)
List acc/org/proj protection rules

### Required Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
  **accountIdentifier** | **string**| Account Identifier for the Entity. |
 **optional** | ***RulesApiSpaceRuleListOpts** | optional parameters | nil if no parameters

### Optional Parameters
Optional parameters are passed through a pointer to a RulesApiSpaceRuleListOpts struct
Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------

 **orgIdentifier** | **optional.String**| Organization Identifier for the Entity. |
 **projectIdentifier** | **optional.String**| Project Identifier for the Entity. |
 **query** | **optional.String**| The substring by which the repository protection rules are filtered. |
 **type_** | [**optional.Interface of []string**](string.md)| The types of rules to include. |
 **order** | **optional.String**| The order of the output. | [default to asc]
 **sort** | **optional.String**| The field by which the protection rules are sorted. | [default to created_at]
 **page** | **optional.Int32**| The page to return. | [default to 1]
 **limit** | **optional.Int32**| The maximum number of results to return. | [default to 30]
 **inherited** | **optional.Bool**| The result should inherit entities from parent spaces. | [default to false]

### Return type

[**[]OpenapiRule**](OpenapiRule.md)

### Authorization

[bearerAuth](../README.md#bearerAuth), [x-api-key](../README.md#x-api-key)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **SpaceRuleUpdate**
> OpenapiRule SpaceRuleUpdate(ctx, accountIdentifier, ruleIdentifier, optional)
Update acc/org/proj protection rule

### Required Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
  **accountIdentifier** | **string**| Account Identifier for the Entity. |
  **ruleIdentifier** | **string**|  |
 **optional** | ***RulesApiSpaceRuleUpdateOpts** | optional parameters | nil if no parameters

### Optional Parameters
Optional parameters are passed through a pointer to a RulesApiSpaceRuleUpdateOpts struct
Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------


 **body** | [**optional.Interface of RulesRuleIdentifierBody**](RulesRuleIdentifierBody.md)|  |
 **orgIdentifier** | **optional.**| Organization Identifier for the Entity. |
 **projectIdentifier** | **optional.**| Project Identifier for the Entity. |

### Return type

[**OpenapiRule**](OpenapiRule.md)

### Authorization

[bearerAuth](../README.md#bearerAuth), [x-api-key](../README.md#x-api-key)

### HTTP request headers

 - **Content-Type**: application/json
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)
