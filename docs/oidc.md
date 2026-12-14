# Optional OIDC login

Add OIDC to sign in with an identity provider. Register this callback with your provider for each configured origin:

```text
https://YOUR_SERVER:YOUR_PORT/auth/oauth2/external/authorization-code-callback
```

With LemonGate stopped, add a `federation` field to its private `config.json`, preserving the other fields:

```json
{
  "federation": {
    "driver": "gitlab",
    "issuer": "https://gitlab.com",
    "client_id": "YOUR_APPLICATION_ID",
    "client_secret_file": "/secrets/gitlab-client-secret",
    "allowed_subjects": ["YOUR_IMMUTABLE_OIDC_SUBJECT"]
  }
}
```

Mount the secret file privately. For GitLab, use `openid`, `email`, `profile` scopes and your numeric user ID as the subject string ([provider guide](https://docs.gitlab.com/integration/openid_connect_provider/)). For another provider, use driver `generic` with its issuer URL. Restrict access by the provider's immutable subject ID, not an email address.

Restart LemonGate and verify the permitted account. Local password login remains available.
