<!-- NB: This page is meant to be embedded in Cluster API book -->
# Using clusterawsadm to fulfill prerequisites

## Requirements

- Linux or MacOS (Windows isn't supported at the moment).
- AWS credentials.
- [AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/installing.html)
- [jq](https://stedolan.github.io/jq/download/)

## IAM resources

### With `clusterawsadm`

Get the latest [clusterawsadm](https://github.com/kubernetes-sigs/cluster-api-provider-aws/releases)
and place it in your path.

Cluster API Provider AWS ships with clusterawsadm, a utility to help you manage
IAM objects for this project.

In order to use clusterawsadm you must have an administrative user in an AWS account.
Once you have that administrator user you need to set your environment variables:

* `AWS_REGION`
* `AWS_ACCESS_KEY_ID`
* `AWS_SECRET_ACCESS_KEY`
* `AWS_SESSION_TOKEN` (if you are using Multi-factor authentication)

After these are set run this command to get you up and running:

```bash
clusterawsadm bootstrap iam create-cloudformation-stack
```

Additional policies can be added by creating a configuration file

```yaml
apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  controlPlane:
    extraPolicyAttachments:
      - arn:aws:iam::<AWS_ACCOUNT>:policy/my-policy
      - arn:aws:iam::aws:policy/AmazonEC2FullAccess
  nodes:
    extraPolicyAttachments:
      - arn:aws:iam::<AWS_ACCOUNT>:policy/my-other-policy
```

and passing it to clusterawsadm as follows

```bash
clusterawsadm bootstrap iam create-cloudformation-stack --config bootstrap-config.yaml
```

These will be added to the control plane and node roles respectively when they are created.

> **Note:** If you used the now deprecated `clusterawsadm alpha bootstrap` 0.5.4 or earlier to create IAM objects for the
> Cluster API Provider for AWS, using `clusterawsadm bootstrap iam` 0.5.5 or later will, by default, remove the bootstrap
> user and group. Anything using those credentials to authenticate will start experiencing authentication failures. If you
> rely on the bootstrap user and group credentials, specify `bootstrapUser.enable = true` in the configuration file, like
> this:
>
> ```yaml
> apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
> kind: AWSIAMConfiguration
> spec:
>   bootstrapUser:
>     enable: true
> ```

#### With EKS Support

The pre-requisities for EKS are enabled by default. However, if you want to use some of the optional features of EKS (see [here](eks/enabling.md) for more information on what these are) then you will need to enable these features via the configuration file. For example:

```yaml
apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  eks:
    iamRoleCreation: false # Set to true if you plan to use the EKSEnableIAM feature flag to enable automatic creation of IAM roles
    managedMachinePool:
      disable: false # Set to false to enable creation of the default node role for managed machine pools
    fargate:
      disable: false # Set to false to enable creation of the default role for the fargate profiles
```

and then use that configuration file:

```bash
clusterawsadm bootstrap iam create-cloudformation-stack --config bootstrap-config.yaml
```

#### Enabling EventBridge Events

To enable EventBridge instance state events, additional permissions must be granted along with enabling the feature-flag.
Additional permissions for events and queue management can be enabled through the configuration file as follows:

```yaml
apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  ...
  eventBridge:
    enable: true
  ...
```

#### Cross Account Role Assumption

CAPA, by default, does not provide the necessary permissions to allow cross-account role assumption, which can be used to manage clusters in other environments. This is documented [here](multitenancy.md#necessary-permissions-for-assuming-a-role).

To split the permissions between a management account and workload accounts, set `accountType` in each account's configuration and render a separate stack for each one.

The management account runs the controllers. Its stack grants only the permission to assume the workload roles listed in `assumableRoleARNs`. It does not grant the permissions to create AWS resources:

```yaml
apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Management
  assumableRoleARNs:
  - arn:aws:iam::<WORKLOAD_ACCOUNT>:role/controllers.cluster-api-provider-aws.sigs.k8s.io
```

Each workload account runs the clusters. Its controllers role trusts only the principals listed in `trustStatements`, and it has the permissions to create the AWS resources for those clusters:

```yaml
apiVersion: bootstrap.aws.infrastructure.cluster.x-k8s.io/v1beta1
kind: AWSIAMConfiguration
spec:
  accountType: Workload
  clusterAPIControllers:
    trustStatements:
    - Effect: Allow
      Principal:
        AWS:
        - arn:aws:iam::<MANAGEMENT_ACCOUNT>:role/controllers.cluster-api-provider-aws.sigs.k8s.io
      Action:
      - sts:AssumeRole
      - sts:TagSession
      Condition:
        StringEquals:
          "sts:ExternalId": <EXTERNAL_ID>
```

Render and check each stack before applying it:

```bash
clusterawsadm bootstrap iam print-policy --config management.yaml --document AWSIAMManagedPolicyControllers
clusterawsadm bootstrap iam create-cloudformation-stack --config management.yaml
```

Keep these in mind when you use this configuration:

* The workload role's trust policy needs `sts:TagSession` for EKS Pod Identity, as in the Workload example above and AWS's cross-account example. Pod Identity session tags are transitive, so they are passed on to the `AssumeRole` call. The management stack also grants `sts:TagSession` when EKS is enabled, as AWS's example does for the source role. AWS does not say whether the source side strictly requires it.
* Explicit `assumableRoleARNs` are required whenever the workload controllers role name differs from the management stack's controllers role name: a different `namePrefix` or `nameSuffix`, or an IAM path set with `controlPlane.path`. The default matches only the management stack's own controllers role name in any account, so `AssumeRole` is otherwise denied. Set the exact workload role ARNs for the tightest scope.
* With `accountType: Management`, every cluster must reference an `AWSClusterRoleIdentity`. The controllers' own credentials cannot create AWS resources in this stack, so clusters without one are denied.
* If `bootstrapUser.enable` is true, the bootstrap user's group also receives only the reduced policy.
* An account that hosts both the controllers and CAPA clusters should leave `accountType` unset, which renders the full policy. Alternatively, render a `Workload` stack with a different `stackName` and `nameSuffix` (or `namePrefix`). The management stack then needs an explicit `assumableRoleARNs` entry for that role, and the EKS service roles must be disabled in one of the two stacks, because their names do not change.
* Older `clusterawsadm` versions ignore `accountType` and `assumableRoleARNs` and render the full policy. Check the output of `print-policy` with the version you are using before applying the stack.
* Cross-account EventBridge instance-state events do not work today, because the instance-state poller looks for its queue in the management account. The examples above therefore leave `eventBridge` disabled.

### Without `clusterawsadm`

This is not a recommended route as the policies are very specific and will
change with new features.

If you do not wish to use the `clusteradwsadm` tool then you will need to
understand exactly which IAM policies and groups we are expecting. There are
several policies, roles and users that need to be created. Please see our
[controller policy][controllerpolicy] file to understand the permissions that are necessary.

You can use `clusteradwadm` to print out the needed IAM policies, e.g.

```bash
clusterawsadm bootstrap iam print-policy --document AWSIAMManagedPolicyControllers --config bootstrap-config.yaml
```

[controllerpolicy]: https://github.com/kubernetes-sigs/cluster-api-provider-aws/blob/0e543e0eb30a7065c967f5df8d6abd872aa4ff0c/pkg/cloud/aws/services/cloudformation/bootstrap.go#L149-L188

## SSH Key pair

If you plan to use SSH to access the instances created by Cluster API Provider AWS
then you will need to specify the name of an existing SSH key pair within the region
you plan on using. If you don't have one yet, a new one needs to be created.

### Create a new key pair

```bash
# Save the output to a secure location
aws ec2 create-key-pair --key-name default --output json | jq .KeyMaterial -r
-----BEGIN RSA PRIVATE KEY-----
[... contents omitted ...]
-----END RSA PRIVATE KEY-----
```

If you want to save the private key directly into AWS Systems Manager Parameter
Store with KMS encryption for security, you can use the following command:

```bash
aws ssm put-parameter --name "/sigs.k8s.io/cluster-api-provider-aws/ssh-key" \
  --type SecureString \
  --value "$(aws ec2 create-key-pair --key-name default --output json | jq .KeyMaterial -r)"
```

### Adding an existing public key to AWS

```bash
# Replace with your own public key
aws ec2 import-key-pair \
  --key-name default \
  --public-key-material "$(cat ~/.ssh/id_rsa.pub)"
```

> **NB**: Only RSA keys are supported by AWS.

## Setting up the environment

The current iteration of the Cluster API Provider AWS relies on credentials
being present in your environment. These then get written into the cluster
manifests for use by the controllers.

E.g.

```bash
export AWS_REGION=us-east-1 # This is used to help encode your environment variables
export AWS_ACCESS_KEY_ID=<your-access-key>
export AWS_SECRET_ACCESS_KEY=<your-secret-access-key>
export AWS_SESSION_TOKEN=<session-token> # If you are using Multi-Factor Auth.
```

**Note**: The credentials used must have the appropriate permissions for use by the controllers.
You can get the required policy statement by using the following command:

```bash
clusterawsadm bootstrap iam print-policy --document AWSIAMManagedPolicyControllers --config bootstrap-config.yaml
```

> To save credentials securely in your environment, [aws-vault](https://github.com/99designs/aws-vault) uses
> the OS keystore as permanent storage, and offers shell features to securely
> expose and setup local AWS environments.
