# Security

**knockin does not replace the login of your services.** It limits who can reach them. Keep
the login of each protected service on.

If all your devices can run a VPN, a VPN is the safer choice.

Versions `0.0.x` have no sign-in yet. The parts of this page about admissions after a sign-in
apply from version 0.1.0.

## An Admission Is for an Address

An admission is not for a person or a device. All devices behind the address get access.

- Some providers share one IPv4 address between many customers (carrier-grade NAT). Mobile
  networks do this often. An admission then includes those customers.
- In a hotel or a café, an admission includes all guests.

## knockin Must See the Real Address

If something in front of knockin hides the address of the client, all clients look the same.
One admission can then let everyone in.

- From version 0.1.0, knockin refuses to admit private addresses by default. Such an
  address usually means that the network setup hides the client.
- knockin cannot detect the public address of a CDN or a tunnel. Do not use knockin behind
  one unless your proxy restores the address of the client.
- knockin reads the client address only from the proxies that you configure. Any other
  sender could forge it.

## Verify an Image

The release workflow signs each image with [cosign](https://docs.sigstore.dev/) and without a
stored key. The signature proves that this workflow built the image from the `main` branch.
Replace `VERSION` with the version that you use:

```sh
cosign verify \
  --certificate-identity https://github.com/knoppiks/knockin/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/knoppiks/knockin:VERSION
```

The image also has a signed provenance. It names the commit and the workflow run:

```sh
gh attestation verify oci://ghcr.io/knoppiks/knockin:VERSION --repo knoppiks/knockin
```
