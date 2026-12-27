# Security

**knockin does not replace the login of your services.** It limits who can reach them. Keep
the login of each protected service on.

If all your devices can run a VPN, a VPN is the safer choice.

## An Admission Is for an Address

An admission is not for a person or a device. All devices behind the address get access.

- Some providers share one IPv4 address between many customers (carrier-grade NAT). Mobile
  networks do this often. An admission then includes those customers.
- In a hotel or a café, an admission includes all guests.

## knockin Must See the Real Address

If something in front of knockin hides the address of the client, all clients look the same.
One admission can then let everyone in.

- knockin refuses to admit private addresses. Such an address usually means that the network
  setup hides the client.
- knockin cannot detect the public address of a CDN or a tunnel. Do not use knockin behind
  one unless your proxy restores the address of the client.
- knockin reads the client address only from the proxies that you configure. Any other
  sender could forge it.
