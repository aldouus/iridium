# Darkline PDF assets

Iridium embeds these files in WebAssembly. Native builds use the same data from Darkline directly.

Both files come from [Darkline v1.3.1](https://github.com/anomalyco/darkline/tree/b65bf3445481b4b5cd7a226a858c807004043e35). The pinned viewer uses the same Rune revision as Iridium.

When updating Darkline, copy the following files from the output of its [web build](https://github.com/anomalyco/darkline/blob/b65bf3445481b4b5cd7a226a858c807004043e35/scripts/web.sh).

- `assets/standard-fonts.bin` contains the 14 standard PDF fonts in DLF1 format.
- `assets/cmaps.brotli` contains the compressed character maps.

Copy the [license notices](../licenses/) with the files. Run `scripts/check-web` to verify the font data and text rendering.
