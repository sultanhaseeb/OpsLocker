# Backup to S3

OpsLocker can save an encrypted copy of a profile in your own S3 bucket. AWS only gets
the encrypted vault file, which nobody can open without your master password or recovery
key. OpsLocker uses the AWS CLI on your computer, so it never sees or saves AWS keys.

The names of your profiles are readable in the bucket, as they are on the lock screen.

## 1. Make a bucket

Use a bucket only for this. Keep **Block all public access** on, and turn on
**versioning**: each backup then adds a version and keeps the ones before it. OpsLocker
does not accept a bucket without versioning.

```sh
aws s3api create-bucket --bucket MY-BUCKET --region eu-central-1 \
  --create-bucket-configuration LocationConstraint=eu-central-1
aws s3api put-bucket-versioning --bucket MY-BUCKET \
  --versioning-configuration Status=Enabled
```

## 2. Allow only what it needs

Give this policy to the role or user that you sign in with. Change `MY-BUCKET` in all
three places. It can't delete anything, so a stolen laptop can't remove your backups.

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": "s3:GetBucketVersioning",
      "Resource": "arn:aws:s3:::MY-BUCKET"
    },
    {
      "Effect": "Allow",
      "Action": "s3:ListBucketVersions",
      "Resource": "arn:aws:s3:::MY-BUCKET",
      "Condition": { "StringLike": { "s3:prefix": "opslocker/*" } }
    },
    {
      "Effect": "Allow",
      "Action": ["s3:PutObject", "s3:GetObject", "s3:GetObjectVersion"],
      "Resource": "arn:aws:s3:::MY-BUCKET/opslocker/*"
    }
  ]
}
```

## 3. Sign in

Install the [AWS CLI](https://aws.amazon.com/cli/), version 2. We suggest AWS SSO (IAM
Identity Center) with a second factor, because its sign-in expires by itself:

```sh
aws configure sso
```

Any other AWS CLI profile works too.

## 4. Back up

In OpsLocker, open Settings, choose **Set up S3 backup**, and type the bucket and the AWS
profile. This saves a first copy. After that, use **Back up now**; OpsLocker does not do
it by itself yet. Each OpsLocker profile has its own backup, so set it up in each one.

If your sign-in has expired, OpsLocker shows a button that opens the AWS sign-in page.

## Restore on a new computer

1. Install OpsLocker and the AWS CLI, and run `aws configure sso`.
2. On the first screen of OpsLocker, choose **Restore from S3**.
3. Type the bucket, choose **Show backups** and pick one. You see the last 20 versions of
   each profile.
4. Unlock it with the master password it had at that time, or with its recovery key.
