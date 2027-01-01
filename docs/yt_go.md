La mejor opción 100% Go es **`github.com/kkdai/youtube/v2`**. Ya trae descarga por trozos y devuelve un `io.ReadCloser`, así que puedes empezar a reproducir sin esperar el archivo completo.

## Por qué encaja

- Es una librería nativa en Go, sin yt-dlp ni binarios externos. `GetStream` y `GetStreamContext` devuelven el stream y el tamaño total del formato elegido. [pkg.go](https://pkg.go.dev/github.com/kkdai/youtube/v2)
- El `Client` tiene el campo `ChunkSize`, que define el tamaño de los trozos al descargar en chunks. El valor por defecto es 2 MB, y hay constantes como `Size1Mb`, `Size2Mb` y `Size10Mb`. También tiene `MaxRoutines` para descargar en paralelo. [pkg.go](https://pkg.go.dev/github.com/kkdai/youtube/v2)
- Con `GetStreamContext` puedes cancelar la descarga al cambiar de canción. [pkg.go](https://pkg.go.dev/github.com/kkdai/youtube/v2)
- Acepta URL de YouTube. YouTube Music usa los mismos IDs de video, así que de una URL de `music.youtube.com` puedes sacar el `v=` y pasárselo a `GetVideo`. Esto último es por mi conocimiento general, no lo comprobé en las fuentes.

## Ejemplo mínimo

```go
client := youtube.Client{ChunkSize: youtube.Size1Mb} // trozos pequeños

video, err := client.GetVideo("https://music.youtube.com/watch?v=ID")
if err != nil { /* ... */ }

formats := video.Formats.Type("audio") // solo audio
formats.Sort()
stream, size, err := client.GetStreamContext(ctx, video, &formats[0])
if err != nil { /* ... */ }
defer stream.Close()

// stream es un io.ReadCloser: pásalo al decodificador mientras se descarga
```

Para mejorar el arranque, usa un `ChunkSize` de 256 KB a 1 MB. Envuelve el stream en un `bufio.Reader` y empieza a decodificar en cuanto lleguen los primeros bytes.

## Limitaciones

- La librería usa `AndroidClient` por defecto. Según su documentación, el cliente Android VR solo sirve un prefijo de los streams de googlevideo y da HTTP 403 en el resto. El cliente `android_sdkless` sí devuelve URLs completas. Si la canción se corta, prueba a cambiar `youtube.DefaultClient` a ese cliente. [pkg.go](https://pkg.go.dev/github.com/kkdai/youtube/v2)
- YouTube cambia su protocolo a menudo y estas librerías se rompen de vez en cuando. Fija una versión que funcione y actualízala cuando haya fallos.
- Los formatos de audio suelen ser webm/opus o m4a/aac. Necesitas un decodificador en Go puro para ellos, y eso es lo más difícil de mantener 100% nativo. `beep` decodifica mp3, wav, flac y ogg vorbis, pero no opus ni aac de forma directa. Para opus puedes probar `pion/opus` o un binding de `libopus`, que usa cgo. No lo verifiqué en las fuentes.
