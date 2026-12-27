# FamilyCloud

Fotos und Videos der Familie: am iPhone auswählen, im Heimnetz auf das NAS
(zum Beispiel an der FRITZ!Box) hochladen, gemeinsam ansehen und in Alben sammeln.

## Einrichten

1. **NAS einbinden.** In Home Assistant unter **Einstellungen → System → Speicher**
   muss das NAS mit der Verwendung **„Freigabe“** oder **„Medien“** eingebunden
   sein. Mit „Backup“ kommt FamilyCloud nicht daran. Der FRITZ!Box-Benutzer
   braucht Schreibrechte.
2. **FamilyCloud starten** und in der Seitenleiste öffnen.
3. **Speicher:** den Ordner auf dem NAS wählen. Dort entsteht der Ordner `FamilyCloud`.
4. **Nutzer:** für jedes Familienmitglied einen Zugang anlegen. Das Passwort wird
   nur einmal angezeigt.
5. **QR-Code** mit der iPhone-Kamera scannen, anmelden und die Seite über
   „Teilen → Zum Home-Bildschirm“ ablegen.

Gib Home Assistant in der FRITZ!Box eine feste IP-Adresse, damit die Links gültig
bleiben. Die Adresse lässt sich unter **Einstellungen** ändern.

## Hochladen

- Die Seite muss offen und der Bildschirm an bleiben. Eine Web-App kann auf dem
  iPhone nicht im Hintergrund hochladen.
- Wird die Verbindung unterbrochen, geht es von selbst weiter. Wurde die Seite
  geschlossen, wähle dieselben Fotos noch einmal aus: Fertige werden
  übersprungen, angefangene fortgesetzt.
- Fotos werden als JPEG gespeichert. Videos bleiben so, wie das iPhone sie liefert.
- Ist der USB-Speicher mit FAT32 formatiert, sind höchstens 4 GB pro Datei möglich.

## Rechte

Alle sehen alle Fotos und Alben und können Fotos in jedes Album legen. Löschen
kann jeder nur eigene Fotos, der Admin alle. Gelöschtes liegt 30 Tage im
Papierkorb. Wird ein Nutzer gelöscht, bleiben seine Fotos erhalten.

## Ordner auf dem NAS

    FamilyCloud/Anna/2026/12/2026-12-24_18-30-12.jpg
    FamilyCloud/Papierkorb/
    FamilyCloud/.familycloud/      Kennung und Sicherungen, nicht löschen

Dateien, die du von Hand in diese Ordner kopierst, erscheinen nicht in der App.

## Sicherung

Nutzer, Alben und die Fotoliste werden täglich in `.familycloud` gesichert (die
letzten 7 Tage). Nach einer Neuinstallation wählst du einfach denselben Ordner,
dann ist alles wieder da. Die Fotos selbst liegen nur auf dem NAS: Kopiere sie
regelmäßig auf eine zweite Festplatte.

## Sicherheit

Die Familienansicht (Port 8090) antwortet nur auf Anfragen aus dem Heimnetz. Sie
läuft über HTTP, also unverschlüsselt. Verwende deshalb Passwörter, die ihr
nirgends sonst nutzt, und gib den Port nicht in der FRITZ!Box frei. Der
Admin-Bereich ist nur über Home Assistant erreichbar.
