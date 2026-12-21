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
	"testing"
)

func TestPrintPolicyDocumentNotRendered(t *testing.T) {
	tests := []struct {
		name     string
		config   string
		document string
		wantErr  bool
	}{
		{
			name:     "all policies",
			document: "",
		},
		{
			name:     "controllers policy",
			document: "AWSIAMManagedPolicyControllers",
		},
		{
			name:     "EKS controllers policy with EKS enabled",
			document: "AWSIAMManagedPolicyControllersEKS",
		},
		{
			name:     "EKS controllers policy with EKS disabled",
			config:   "apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1\nkind: AWSIAMConfiguration\nspec:\n  eks:\n    disable: true\n",
			document: "AWSIAMManagedPolicyControllersEKS",
			wantErr:  true,
		},
		{
			name:     "EKS controllers policy with accountType Management",
			config:   "apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1\nkind: AWSIAMConfiguration\nspec:\n  accountType: Management\n",
			document: "AWSIAMManagedPolicyControllersEKS",
			wantErr:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := printPolicyCmd()
			if tc.config != "" {
				path := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(path, []byte(tc.config), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := cmd.Flags().Set("config", path); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmd.Flags().Set("document", tc.document); err != nil {
				t.Fatal(err)
			}

			err := cmd.RunE(cmd, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("print-policy --document %q error = %v, wantErr %v", tc.document, err, tc.wantErr)
			}
		})
	}
}
