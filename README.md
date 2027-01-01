# knockin

knockin gives a whole household access to your self-hosted services after one sign-in. A
member signs in on a phone with OpenID Connect. knockin then admits the public IP address of
that connection, so TVs and apps that cannot sign in also get access.

knockin is a forward-auth server: your reverse proxy asks it about each request.

> [!IMPORTANT]
> **knockin is not ready for use yet.** Versions `0.0.x` have no sign-in. They only let fixed
> address ranges pass. The first usable version is 0.1.0.

**knockin does not replace the login of your services.** It limits who can reach them. Read
the [security notes](docs/security.md) before you use it.

## Documentation

- [How it works](docs/how-it-works.md)
- [Configuration](docs/configuration.md)
- [Sign-in](docs/sign-in.md)
- [Manage admissions](docs/manage-admissions.md)
- [Traefik](docs/traefik.md)
- [Security](docs/security.md)

## Roadmap

| Version | Content                                                                 |
|---------|-------------------------------------------------------------------------|
| 0.1.0   | Sign-in, renewal and revocation, with Traefik and one SQLite file       |
| 0.2.0   | IPv4 and IPv6 with one sign-in, metrics, several replicas on Kubernetes |
| Later   | Caddy and nginx                                                         |

## Similar Projects

[knocker](https://github.com/FarisZR/knocker) (API keys, firewalld),
[nginx-ip-whitelister](https://github.com/zuavra/nginx-ip-whitelister) (secret links),
[Pangolin IP Rule Manager](https://github.com/joe-cole1/pangolin-ip-rule-manager) (Pangolin).

## License

[Apache License 2.0](LICENSE)
