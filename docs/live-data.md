# Live data

The present state of the car: battery, charge, position, doors, tyres, climate, messages. [What data you get](data.md#what-you-get) has the whole list.

> **Unofficial.** This relies on a private API that can change or close at any time, and XPENG
> could restrict an account that uses it. Use it at your own risk.

## What it needs

- For Home Assistant, the MQTT broker that it uses.
- **A second XPENG account**, with the car shared to it from your main account.
  XPENG allows one session per account, so using your own would sign your phone
  out. Do not leave the second account signed in to the XPENG app.
- **The app's client certificate**, which this project does not provide.

## The certificate

XPENG's servers use mutual TLS. Without the client certificate of the official
app, they refuse a request before they look at any account
(`400 No required SSL certificate was sent`). The certificate identifies the app,
not you, and it is the same for every user.

It belongs to XPENG, so it is not in this repository. **Never publish it, and
never put it in an issue.** xpengtoolkit explains
[how to extract it from your own copy of the app](https://github.com/xpengtoolkit/xpengtoolkit/blob/HEAD/custom_components/xpeng/certs/README.md).
You need three files: `ca-chain.crt`, `client-cert-0.pem` and `client-key.pem`.

## First login

1. On the [setup page](settings.md#the-setup-page), turn on "Live data", choose the three files and
   press "Test". This uses no account.
2. Type the email and the password of the second account, and save.
3. On http://localhost:8090, log in. XPENG usually asks for a captcha, which you
   solve there.

**Never delete the `data` volume.** It holds the device id, and a new one looks
like a new phone to XPENG. **Never run two copies** with the same account: each
one ends the other's session.

## When the session ends

The program renews its session by itself. If XPENG ends it, the program logs in
again once with the same device id. If XPENG then wants a captcha, it stops:
`Login required` turns on in Home Assistant, and you log in on the page. It
does not try after a session shorter than an hour.

---

[All the documentation](README.md) · [Back to the project](../README.md)
