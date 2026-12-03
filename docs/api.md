# Automation and API

Scripts on your LAN can use an API token instead of the browser login. Create one under **System → Access** and choose `read` or `admin`; the token is shown once.

```sh
curl -H "Authorization: Bearer tgt_..." http://192.168.50.1/api/v1/system/info
```

`read` tokens can only read. No token can manage tokens, change the password or flash firmware. The OpenAPI spec is served at `/api/openapi.json`.
