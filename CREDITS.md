# Credits

mesh-node relays the packets of a mesh protocol designed by others. Thank you
to everyone who built it.

## bitchat

- Project: **bitchat** — <https://github.com/permissionlesstech/bitchat>
- Licence: The Unlicense (public-domain dedication) —
  [`third_party_licenses/bitchat-Unlicense.txt`](third_party_licenses/bitchat-Unlicense.txt)
- What we took: the v2 binary packet format (header layout, flags, message
  types), the packet id used for deduplication and the TTL-limited relaying
  rules, reimplemented here in Go.

## bitchat-android

- Project: **bitchat-android** — <https://github.com/permissionlesstech/bitchat-android>
- Licence: GNU General Public License version 3 —
  [`third_party_licenses/bitchat-android-GPL-3.0.txt`](third_party_licenses/bitchat-android-GPL-3.0.txt)
- The node must stay byte-compatible with the Neo Mambí apps, whose mesh layer
  ([freedom-mesh](https://github.com/NeoMambiOrg/freedom-mesh)) adapts code
  from bitchat-android. mesh-node is distributed under the same licence family
  (GPL-3.0-or-later).

bitchat and bitchat-android are independent projects. They are not affiliated
with Neo Mambi, LLC and do not endorse this software.

## Libraries

See [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
