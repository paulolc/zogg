FROM gcr.io/distroless/static
COPY zogg /usr/local/bin/zogg
ENTRYPOINT [ "/usr/local/bin/zogg" ]
