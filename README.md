# FamilyCloud für Home Assistant

Fotos und Videos der Familie vom iPhone auf das NAS hochladen, ansehen und in
Alben sammeln. Nur im Heimnetz, ohne fremde Cloud.

## Installieren

1. In Home Assistant den **Add-on-Store** (App-Store) öffnen, oben rechts
   **⋮ → Repositories**.
2. `https://github.com/chza26/familycloud-ha` hinzufügen.
3. **FamilyCloud** installieren und starten.

Alles Weitere steht in der [Anleitung](familycloud/DOCS.md).

## Entwickeln

- `source/`: Go-Programm, Oberfläche in `source/web` (Vue)
- `./build.sh 2026.12.2`: testet und baut eine neue Version

Verwendete Bausteine: Vue, bbolt, golang.org/x/image und x/crypto, rsc.io/qr,
[gen2brain/h265](https://github.com/gen2brain/h265) (MIT) für HEIC und die
Schrift Montserrat (SIL Open Font License).
