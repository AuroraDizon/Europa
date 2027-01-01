# Security

## Reporting a problem

Please **don't open a public issue** for a security problem. Instead, use GitHub's private reporting: the **Security** tab of this repository › **Report a vulnerability**. Say what you found, how to make it happen, and which version (at the bottom of Europa's settings).

You'll get an answer as soon as possible. This is a small volunteer project, so please allow a few days. Once a fix is released, you're welcome to write about what you found, and you'll be thanked in the release notes unless you'd rather not be.

## Supported versions

Only the newest release gets fixes. Europa updates itself unless that's switched off.

## How Europa protects things

- **The window** is a page served by Europa itself. It answers only on this computer (127.0.0.1), and only to its own window. Requests from other web pages are refused.
- **Phones and other computers** get in with a code that works once, for ten minutes, and stops working after ten wrong tries. Each then has a key of its own that can be taken away under *Phone*. Europa keeps only a fingerprint of those keys. Sharing is off until you turn it on.
- **Europa on another computer** can be given a code of a second kind. It may then also add folders, edit songs and their files, set up Last.fm and ListenBrainz, and connect or remove devices, but not close, update or set up Europa itself, or turn sharing off. A browser can never use such a code. The other computer keeps its key in Europa's settings folder; *Forget it* deletes it there, and *Phone* takes it away here.
- **That connection is not encrypted by Europa.** Someone on the same network could read it. Between home and away, use something that encrypts, such as Tailscale, and don't open Europa's port to the internet directly.
- **Your ListenBrainz token and Last.fm key** are kept in Europa's settings folder, on the computer or phone where you connect them. Europa never shows the token again or writes it in a message, and sends it only to ListenBrainz, encrypted. If you connect from another computer, the token first goes to your Europa over the connection described above. *Disconnect* deletes the token.
- **Friends** meet with a link that works once, within a week. What they send each other is sealed (X25519, AES-256-GCM) with a key only those two have, and a message can't be used twice. The songs you play together are encrypted on the way, but not protected against being changed. A friend can only fetch a song while it's on in a room you share.
- **Updates** come from this project's releases. Europa only installs a program whose signature and checksum match the key built into it, and goes back to the old version if the new one doesn't start.
- **Your files** stay where they are. Europa changes one only when you edit it, and checks the new copy before it replaces the old one.
- **What goes over the internet** is listed in the [read me](README.md#what-goes-over-the-internet). Europa has no accounts and collects nothing.
