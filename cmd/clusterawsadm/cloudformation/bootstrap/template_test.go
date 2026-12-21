/*
Copyright 2020 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package bootstrap

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/awslabs/goformation/v4/cloudformation"
	cfn_iam "github.com/awslabs/goformation/v4/cloudformation/iam"
	"github.com/sergi/go-diff/diffmatchpatch"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	infrav1 "sigs.k8s.io/cluster-api-provider-aws/v2/api/v1beta2"
	bootstrapv1 "sigs.k8s.io/cluster-api-provider-aws/v2/cmd/clusterawsadm/api/bootstrap/v1beta1"
	iamv1 "sigs.k8s.io/cluster-api-provider-aws/v2/iam/api/v1beta1"
)

func TestRenderCloudformation(t *testing.T) {
	cases := []struct {
		fixture  string
		template func() Template
	}{
		{
			fixture:  "default",
			template: NewTemplate,
		},
		{
			fixture: "with_ssm_secret_backend",
			template: func() Template {
				t := NewTemplate()
				t.Spec.SecureSecretsBackends = []infrav1.SecretBackend{
					infrav1.SecretBackendSSMParameterStore,
				}
				return t
			},
		},
		{
			fixture: "with_all_secret_backends",
			template: func() Template {
				t := NewTemplate()
				t.Spec.SecureSecretsBackends = []infrav1.SecretBackend{
					infrav1.SecretBackendSecretsManager,
					infrav1.SecretBackendSSMParameterStore,
				}
				return t
			},
		},
		{
			fixture: "with_s3_bucket",
			template: func() Template {
				t := NewTemplate()
				t.Spec.S3Buckets.Enable = true
				return t
			},
		},
		{
			fixture: "customsuffix",
			template: func() Template {
				t := NewTemplate()
				t.Spec.NameSuffix = ptr.To[string](".custom-suffix.com")
				return t
			},
		},
		{
			fixture: "with_bootstrap_user",
			template: func() Template {
				t := NewTemplate()
				t.Spec.BootstrapUser.Enable = true
				return t
			},
		},
		{
			fixture: "with_custom_bootstrap_user",
			template: func() Template {
				t := NewTemplate()
				t.Spec.BootstrapUser.Enable = true
				t.Spec.BootstrapUser.UserName = "custom-bootstrapper.cluster-api-provider-aws.sigs.k8s.io"
				return t
			},
		},
		{
			fixture: "with_different_instance_profiles",
			template: func() Template {
				t := NewTemplate()
				t.Spec.ClusterAPIControllers.AllowedEC2InstanceProfiles = []string{"customrole"}
				return t
			},
		},
		{
			fixture: "with_eks_default_roles",
			template: func() Template {
				t := NewTemplate()
				t.Spec.Nodes.EC2ContainerRegistryReadOnly = true
				t.Spec.EKS.DefaultControlPlaneRole.Disable = false
				t.Spec.EKS.ManagedMachinePool.Disable = false
				t.Spec.EKS.Fargate.Disable = false
				return t
			},
		},
		{
			fixture: "with_eks_kms_prefix",
			template: func() Template {
				t := NewTemplate()
				t.Spec.Nodes.EC2ContainerRegistryReadOnly = true
				t.Spec.EKS.KMSAliasPrefix = "custom-prefix-*"
				return t
			},
		},
		{
			fixture: "with_extra_statements",
			template: func() Template {
				t := NewTemplate()
				t.Spec.BootstrapUser.Enable = true
				t.Spec.ControlPlane.ExtraStatements = iamv1.Statements{
					{
						Effect:   iamv1.EffectAllow,
						Resource: iamv1.Resources{iamv1.Any},
						Action:   iamv1.Actions{"test:action"},
					},
				}
				t.Spec.Nodes.ExtraStatements = iamv1.Statements{
					{
						Effect:   iamv1.EffectAllow,
						Resource: iamv1.Resources{iamv1.Any},
						Action:   iamv1.Actions{"test:node-action"},
					},
				}
				t.Spec.BootstrapUser.ExtraStatements = iamv1.Statements{
					{
						Effect:   iamv1.EffectAllow,
						Resource: iamv1.Resources{iamv1.Any},
						Action:   iamv1.Actions{"test:user-action"},
					},
				}
				t.Spec.ClusterAPIControllers.ExtraStatements = iamv1.Statements{
					{
						Effect:   iamv1.EffectAllow,
						Resource: iamv1.Resources{iamv1.Any},
						Action:   iamv1.Actions{"test:controller-action"},
					},
				}
				return t
			},
		},
		{
			fixture: "with_eks_disable",
			template: func() Template {
				t := NewTemplate()
				t.Spec.EKS.Disable = true
				return t
			},
		},
		{
			fixture: "with_eks_console",
			template: func() Template {
				t := NewTemplate()
				t.Spec.EKS.EnableUserEKSConsolePolicy = true
				return t
			},
		},
		{
			fixture: "with_allow_assume_role",
			template: func() Template {
				t := NewTemplate()
				t.Spec.AllowAssumeRole = true
				return t
			},
		},
		{
			fixture: "with_event_bridge",
			template: func() Template {
				t := NewTemplate()
				t.Spec.EventBridge.Enable = true
				return t
			},
		},
		{
			fixture: "with_management_account",
			template: func() Template {
				t := NewTemplate()
				t.Spec.AccountType = bootstrapv1.AccountTypeManagement
				t.Spec.EventBridge.Enable = true
				return t
			},
		},
		{
			fixture: "with_workload_account",
			template: func() Template {
				t := NewTemplate()
				t.Spec.AccountType = bootstrapv1.AccountTypeWorkload
				t.Spec.EventBridge.Enable = true
				t.Spec.S3Buckets.Enable = true
				t.Spec.SecureSecretsBackends = []infrav1.SecretBackend{
					infrav1.SecretBackendSecretsManager,
					infrav1.SecretBackendSSMParameterStore,
				}
				t.Spec.ClusterAPIControllers.TrustStatements = iamv1.Statements{
					{
						Effect: iamv1.EffectAllow,
						Principal: iamv1.Principals{
							iamv1.PrincipalAWS: []string{"arn:aws:iam::123456789012:role/controllers.cluster-api-provider-aws.sigs.k8s.io"},
						},
						Action: iamv1.Actions{"sts:AssumeRole", "sts:TagSession"},
						Condition: iamv1.Conditions{
							iamv1.StringEquals: map[string]string{"sts:ExternalId": "example-external-id"},
						},
					},
				}
				return t
			},
		},
	}

	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			cfn := cloudformation.Template{}
			data, err := os.ReadFile(path.Join("fixtures", c.fixture+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			err = yaml.Unmarshal(data, cfn)
			if err != nil {
				t.Fatal(err)
			}

			tData, err := c.template().RenderCloudFormation().YAML()
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(tData, data) {
				dmp := diffmatchpatch.New()
				diffs := dmp.DiffMain(string(tData), string(data), false)
				out := dmp.DiffPrettyText(diffs)
				t.Fatalf("Differing output (%s):\n%s", c.fixture, out)
			}
		})
	}
}

var testWorkloadTrust = iamv1.Statements{
	{
		Effect: iamv1.EffectAllow,
		Principal: iamv1.Principals{
			iamv1.PrincipalAWS: []string{"arn:aws:iam::123456789012:role/controllers.cluster-api-provider-aws.sigs.k8s.io"},
		},
		Action: iamv1.Actions{"sts:AssumeRole", "sts:TagSession"},
	},
}

func testManagementTemplate(f func(*Template)) Template {
	t := NewTemplate()
	t.Spec.AccountType = bootstrapv1.AccountTypeManagement
	t.Spec.EventBridge.Enable = true
	f(&t)
	return t
}

func testWorkloadTemplate(f func(*Template)) Template {
	t := NewTemplate()
	t.Spec.AccountType = bootstrapv1.AccountTypeWorkload
	t.Spec.EventBridge.Enable = true
	t.Spec.S3Buckets.Enable = true
	t.Spec.SecureSecretsBackends = []infrav1.SecretBackend{
		infrav1.SecretBackendSecretsManager,
		infrav1.SecretBackendSSMParameterStore,
	}
	t.Spec.ClusterAPIControllers.TrustStatements = testWorkloadTrust
	f(&t)
	return t
}

// testPolicyActions returns the sorted actions granted by a policy document.
func testPolicyActions(doc *iamv1.PolicyDocument) []string {
	var actions []string
	for _, s := range doc.Statement {
		actions = append(actions, s.Action...)
	}
	slices.Sort(actions)
	return actions
}

// testPolicyResources returns the resources of every statement that grants the given action.
func testPolicyResources(doc *iamv1.PolicyDocument, action string) []string {
	var resources []string
	for _, s := range doc.Statement {
		if slices.Contains(s.Action, action) {
			resources = append(resources, s.Resource...)
		}
	}
	return resources
}

func testRenderedPolicy(t *testing.T, cft *cloudformation.Template, name PolicyName) (*iamv1.PolicyDocument, []string) {
	t.Helper()
	res, ok := cft.Resources[string(name)].(*cfn_iam.ManagedPolicy)
	if !ok {
		t.Fatalf("managed policy %s not rendered", name)
	}
	return res.PolicyDocument.(*iamv1.PolicyDocument), res.Roles
}

func testRenderedRoleTrust(t *testing.T, cft *cloudformation.Template, name string) *iamv1.PolicyDocument {
	t.Helper()
	res, ok := cft.Resources[name].(*cfn_iam.Role)
	if !ok {
		t.Fatalf("role %s not rendered", name)
	}
	return res.AssumeRolePolicyDocument.(*iamv1.PolicyDocument)
}

// assertRenderIntegrity checks that every managed policy fits the IAM size limit and that no
// Ref, Fn::GetAtt or DependsOn points at a resource that was not rendered.
func assertRenderIntegrity(t *testing.T, cft *cloudformation.Template) {
	t.Helper()
	for name, res := range cft.Resources {
		mp, ok := res.(*cfn_iam.ManagedPolicy)
		if !ok {
			continue
		}
		b, err := json.Marshal(mp.PolicyDocument)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(strings.Join(strings.Fields(string(b)), "")); n > 6144 {
			t.Errorf("managed policy %s is %d characters without whitespace, limit is 6144", name, n)
		}
	}

	data, err := cft.YAML()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	resources := doc["Resources"].(map[string]any)
	exists := func(name string) bool {
		_, ok := resources[name]
		return ok
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				switch k {
				case "Ref":
					if name, _ := val.(string); !strings.HasPrefix(name, "AWS::") && !exists(name) {
						t.Errorf("dangling Ref to %q", name)
					}
				case "Fn::GetAtt":
					if parts, ok := val.([]any); ok && len(parts) > 0 {
						if name, _ := parts[0].(string); !exists(name) {
							t.Errorf("dangling Fn::GetAtt to %q", name)
						}
					}
				case "DependsOn":
					names, _ := val.([]any)
					if name, ok := val.(string); ok {
						names = []any{name}
					}
					for _, n := range names {
						if name, _ := n.(string); !exists(name) {
							t.Errorf("dangling DependsOn to %q", name)
						}
					}
				}
				walk(val)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(doc)
}

func TestAccountTypePermissionSplit(t *testing.T) {
	const (
		controllersRole     = "controllers.cluster-api-provider-aws.sigs.k8s.io"
		defaultAssumeTarget = "arn:*:iam::*:role/*.cluster-api-provider-aws.sigs.k8s.io"
	)
	managementActions := []string{"sqs:DeleteMessage", "sqs:GetQueueUrl", "sqs:ReceiveMessage", "sts:AssumeRole", "sts:TagSession"}
	slices.Sort(managementActions)

	t.Run("management", func(t *testing.T) {
		cft := testManagementTemplate(func(*Template) {}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		if _, ok := cft.Resources[string(ControllersPolicyEKS)]; ok {
			t.Error("management must not render the EKS controllers policy")
		}
		doc, roles := testRenderedPolicy(t, cft, ControllersPolicy)
		if got := testPolicyActions(doc); !slices.Equal(got, managementActions) {
			t.Errorf("management controller actions = %v, want %v", got, managementActions)
		}
		if got := testPolicyResources(doc, "sts:AssumeRole"); !slices.Equal(got, []string{"arn:*:iam::*:role/" + controllersRole}) {
			t.Errorf("management AssumeRole resources = %v", got)
		}
		if got := testPolicyResources(doc, "sqs:ReceiveMessage"); !slices.Equal(got, []string{"arn:*:sqs:*:*:*-queue"}) {
			t.Errorf("management ReceiveMessage resources = %v", got)
		}
		if !slices.Contains(roles, cloudformation.Ref(AWSIAMRoleControlPlane)) {
			t.Error("management controllers policy should still attach to the control-plane role")
		}
		trust := testRenderedRoleTrust(t, cft, AWSIAMRoleControllers)
		if got := trust.Statement[0].Principal[iamv1.PrincipalService]; !slices.Equal(got, []string{"ec2.amazonaws.com", "pods.eks.amazonaws.com"}) {
			t.Errorf("management controllers trust services = %v", got)
		}
		if _, ok := cft.Resources[AWSIAMInstanceProfileControllers]; !ok {
			t.Error("management must keep the controllers instance profile")
		}
	})

	t.Run("management without EKS", func(t *testing.T) {
		cft := testManagementTemplate(func(tpl *Template) {
			tpl.Spec.EKS.Disable = true
		}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, _ := testRenderedPolicy(t, cft, ControllersPolicy)
		want := []string{"sqs:DeleteMessage", "sqs:GetQueueUrl", "sqs:ReceiveMessage", "sts:AssumeRole"}
		if got := testPolicyActions(doc); !slices.Equal(got, want) {
			t.Errorf("management without EKS actions = %v, want %v", got, want)
		}
	})

	t.Run("management with explicit assumable roles", func(t *testing.T) {
		explicit := []string{"arn:aws:iam::210987654321:role/capa-controllers"}
		cft := testManagementTemplate(func(tpl *Template) {
			tpl.Spec.AssumableRoleARNs = explicit
		}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, _ := testRenderedPolicy(t, cft, ControllersPolicy)
		if got := testPolicyResources(doc, "sts:AssumeRole"); !slices.Equal(got, explicit) {
			t.Errorf("management AssumeRole resources = %v, want %v", got, explicit)
		}
	})

	t.Run("management without event bridge", func(t *testing.T) {
		cft := testManagementTemplate(func(tpl *Template) {
			tpl.Spec.EventBridge.Enable = false
		}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, _ := testRenderedPolicy(t, cft, ControllersPolicy)
		want := []string{"sts:AssumeRole", "sts:TagSession"}
		if got := testPolicyActions(doc); !slices.Equal(got, want) {
			t.Errorf("management without event bridge actions = %v, want %v", got, want)
		}
	})

	t.Run("workload", func(t *testing.T) {
		cft := testWorkloadTemplate(func(*Template) {}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, roles := testRenderedPolicy(t, cft, ControllersPolicy)
		actions := testPolicyActions(doc)
		for _, denied := range []string{"sts:AssumeRole", "sqs:ReceiveMessage", "sqs:DeleteMessage"} {
			if slices.Contains(actions, denied) {
				t.Errorf("workload controllers policy must not grant %s", denied)
			}
		}
		for _, required := range []string{"ec2:RunInstances", "iam:PassRole", "sqs:GetQueueUrl", "secretsmanager:CreateSecret", "ssm:PutParameter", "s3:CreateBucket"} {
			if !slices.Contains(actions, required) {
				t.Errorf("workload controllers policy must grant %s", required)
			}
		}
		if !slices.Equal(roles, []string{cloudformation.Ref(AWSIAMRoleControllers)}) {
			t.Errorf("workload controllers policy roles = %v, want only the controllers role", roles)
		}

		eksDoc, eksRoles := testRenderedPolicy(t, cft, ControllersPolicyEKS)
		if !slices.Equal(eksRoles, []string{cloudformation.Ref(AWSIAMRoleControllers)}) {
			t.Errorf("workload EKS controllers policy roles = %v, want only the controllers role", eksRoles)
		}
		for _, action := range testPolicyActions(eksDoc) {
			if action == "sqs:ReceiveMessage" || action == "sqs:DeleteMessage" {
				t.Errorf("workload EKS controllers policy must not grant %s", action)
			}
		}

		trust := testRenderedRoleTrust(t, cft, AWSIAMRoleControllers)
		if !reflect.DeepEqual(trust.Statement, testWorkloadTrust) {
			t.Errorf("workload controllers trust = %+v, want only the supplied trust statements", trust.Statement)
		}
		if _, ok := cft.Resources[AWSIAMInstanceProfileControllers]; ok {
			t.Error("workload must not render the controllers instance profile")
		}
	})

	t.Run("workload with allow assume role", func(t *testing.T) {
		cft := testWorkloadTemplate(func(tpl *Template) {
			tpl.Spec.AllowAssumeRole = true
		}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, _ := testRenderedPolicy(t, cft, ControllersPolicy)
		if got := testPolicyResources(doc, "sts:AssumeRole"); !slices.Equal(got, []string{defaultAssumeTarget}) {
			t.Errorf("workload AssumeRole resources = %v, want %v", got, defaultAssumeTarget)
		}
		if slices.Contains(testPolicyActions(doc), "sqs:ReceiveMessage") {
			t.Error("workload must not grant sqs:ReceiveMessage")
		}
	})

	t.Run("workload without EKS", func(t *testing.T) {
		cft := testWorkloadTemplate(func(tpl *Template) {
			tpl.Spec.EKS.Disable = true
		}).RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		if _, ok := cft.Resources[string(ControllersPolicyEKS)]; ok {
			t.Error("workload without EKS must not render the EKS controllers policy")
		}
	})

	t.Run("unset", func(t *testing.T) {
		tpl := NewTemplate()
		tpl.Spec.EventBridge.Enable = true
		cft := tpl.RenderCloudFormation()
		assertRenderIntegrity(t, cft)

		doc, roles := testRenderedPolicy(t, cft, ControllersPolicy)
		if !slices.Contains(testPolicyActions(doc), "sqs:ReceiveMessage") {
			t.Error("unset must keep the full EventBridge statement when enabled")
		}
		if _, ok := cft.Resources[string(ControllersPolicyEKS)]; !ok {
			t.Error("unset must render the EKS controllers policy")
		}
		if !slices.Contains(roles, cloudformation.Ref(AWSIAMRoleControlPlane)) {
			t.Error("unset must attach the controllers policy to the control-plane role")
		}
	})
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name        string
		accountType bootstrapv1.AccountType
		trust       iamv1.Statements
		wantErr     bool
	}{
		{name: "unset", accountType: ""},
		{name: "management", accountType: bootstrapv1.AccountTypeManagement},
		{name: "workload with trust statements", accountType: bootstrapv1.AccountTypeWorkload, trust: testWorkloadTrust},
		{name: "workload without trust statements", accountType: bootstrapv1.AccountTypeWorkload, wantErr: true},
		{name: "unknown account type", accountType: "Other", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tpl := NewTemplate()
			tpl.Spec.AccountType = tc.accountType
			tpl.Spec.ClusterAPIControllers.TrustStatements = tc.trust
			err := tpl.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateAssumableRoleARNs(t *testing.T) {
	const validARN = "arn:aws:iam::111122223333:role/controllers"
	tests := []struct {
		name            string
		accountType     bootstrapv1.AccountType
		allowAssumeRole bool
		roleARNs        []string
		wantErr         bool
	}{
		{name: "management with role ARN", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{validARN}},
		{name: "allowAssumeRole with role ARN", allowAssumeRole: true, roleARNs: []string{validARN}},
		{name: "role ARN with path", allowAssumeRole: true, roleARNs: []string{"arn:aws:iam::111122223333:role/path/name"}},
		{name: "wildcards", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:*:iam::*:role/controllers.example"}},
		{name: "aws-us-gov partition", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:aws-us-gov:iam::111122223333:role/controllers"}},
		{name: "aws-cn partition", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:aws-cn:iam::111122223333:role/controllers"}},
		{name: "without sts:AssumeRole", roleARNs: []string{validARN}, wantErr: true},
		{name: "workload without allowAssumeRole", accountType: bootstrapv1.AccountTypeWorkload, roleARNs: []string{validARN}, wantErr: true},
		{name: "empty string", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{""}, wantErr: true},
		{name: "bare wildcard", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"*"}, wantErr: true},
		{name: "user ARN", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:aws:iam::111122223333:user/name"}, wantErr: true},
		{name: "root ARN", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:aws:iam::111122223333:root"}, wantErr: true},
		{name: "role ARN without name", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"arn:aws:iam::111122223333:role/"}, wantErr: true},
		{name: "not an ARN", accountType: bootstrapv1.AccountTypeManagement, roleARNs: []string{"controllers"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tpl := NewTemplate()
			tpl.Spec.AccountType = tc.accountType
			tpl.Spec.AllowAssumeRole = tc.allowAssumeRole
			tpl.Spec.AssumableRoleARNs = tc.roleARNs
			tpl.Spec.ClusterAPIControllers.TrustStatements = testWorkloadTrust
			err := tpl.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
