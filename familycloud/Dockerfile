ARG BUILD_FROM
FROM ${BUILD_FROM}

# ffmpeg liest Aufnahmedatum und Länge von Videos und macht Vorschaubilder.
RUN apk add --no-cache ffmpeg

ARG BUILD_ARCH
# Fertig gebaute Programmdatei, die Oberfläche ist eingebettet (siehe build.sh)
COPY bin/familycloud-${BUILD_ARCH} /usr/bin/familycloud
COPY run.sh /run.sh
RUN chmod a+x /usr/bin/familycloud /run.sh

CMD [ "/run.sh" ]
