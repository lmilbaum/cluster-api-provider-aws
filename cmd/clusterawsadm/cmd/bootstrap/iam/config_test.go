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

package iam

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spf13/cobra"

	bootstrapv1 "sigs.k8s.io/cluster-api-provider-aws/v2/cmd/clusterawsadm/api/bootstrap/v1beta1"
)

func TestGetBootstrapTemplateAccountType(t *testing.T) {
	tests := []struct {
		name            string
		config          string
		wantAccountType bootstrapv1.AccountType
		wantRoleARNs    []string
		wantErr         bool
	}{
		{
			name: "management with assumable role ARNs",
			config: `apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Management
  assumableRoleARNs:
  - arn:aws:iam::210987654321:role/capa-controllers
`,
			wantAccountType: bootstrapv1.AccountTypeManagement,
			wantRoleARNs:    []string{"arn:aws:iam::210987654321:role/capa-controllers"},
		},
		{
			name: "workload with trust statements",
			config: `apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Workload
  clusterAPIControllers:
    trustStatements:
    - Effect: Allow
      Principal:
        AWS:
        - arn:aws:iam::123456789012:role/controllers.cluster-api-provider-aws.sigs.k8s.io
      Action:
      - sts:AssumeRole
`,
			wantAccountType: bootstrapv1.AccountTypeWorkload,
		},
		{
			name: "workload without trust statements",
			config: `apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Workload
`,
			wantErr: true,
		},
		{
			name: "unknown account type",
			config: `apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Other
`,
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tc.config), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := &cobra.Command{}
			addConfigFlag(cmd)
			if err := cmd.Flags().Set("config", path); err != nil {
				t.Fatal(err)
			}

			tpl, err := getBootstrapTemplate(cmd)
			if (err != nil) != tc.wantErr {
				t.Fatalf("getBootstrapTemplate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if tpl.Spec.AccountType != tc.wantAccountType {
				t.Errorf("AccountType = %q, want %q", tpl.Spec.AccountType, tc.wantAccountType)
			}
			if !slices.Equal(tpl.Spec.AssumableRoleARNs, tc.wantRoleARNs) {
				t.Errorf("AssumableRoleARNs = %v, want %v", tpl.Spec.AssumableRoleARNs, tc.wantRoleARNs)
			}
		})
	}
}
