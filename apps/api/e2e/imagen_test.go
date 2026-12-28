//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// limiteImagen es el tamaño máximo que acepta la API (5 MB).
const limiteImagen = 5 << 20

// 7. La imagen se guarda de verdad (metadatos en PostgreSQL y bytes en disco):
// se sube, se lee con caché, se reemplaza y se elimina. Un archivo rechazado no
// debe tocar la imagen que ya estaba.
func imagenDeProducto(t *testing.T, r *reporte) {
	r.seccion("7. Imagen principal")

	var p producto
	estado := pedirJSON(t, http.MethodPost, "/api/productos", map[string]any{
		"departamento_id": deptoBEB,
		"nombre":          "Con imagen",
		"categoria_ids":   []string{catCafeteria},
		"costo_unitario":  1000,
		"tipo_impuesto":   "IVA",
		"permite_venta":   false,
	}, &p)
	r.linea("- alta → %d · %s", estado, p.SKU)

	ruta := "/api/productos/" + p.ID + "/imagen"
	r.linea("- GET antes de subirla → %d", leerImagen(t, urlAPI+ruta, "").estado)

	// Subir y leer: vuelven los mismos bytes que se enviaron.
	original := imagenPNG(t)
	estado, conPNG := subirImagen(t, ruta, original, "Foto de prueba")
	r.linea("- subir PNG → %d · alt %q", estado, conPNG.ImagenAlt)
	if !strings.HasPrefix(conPNG.ImagenURL, urlAPI+ruta+"?v=") {
		t.Fatalf("imagen_url inesperada: %q", conPNG.ImagenURL)
	}

	leida := leerImagen(t, conPNG.ImagenURL, "")
	r.linea("- GET imagen_url → %d · %s · mismos bytes: %t", leida.estado, leida.tipo, bytes.Equal(leida.datos, original))
	r.linea("- caché: %s", leida.cache)
	r.linea("- GET con el ETag recibido → %d", leerImagen(t, conPNG.ImagenURL, leida.etag).estado)

	// Reemplazar: cambia la URL, así ningún navegador se queda con la anterior.
	nueva := imagenJPEG(t)
	estado, conJPEG := subirImagen(t, ruta, nueva, "")
	r.linea("- reemplazar por JPEG → %d · cambia la URL: %t", estado, conJPEG.ImagenURL != conPNG.ImagenURL)
	r.linea("- GET con el ETag anterior → %d", leerImagen(t, urlAPI+ruta, leida.etag).estado)

	// Rechazos: el tipo se decide por el contenido, no por el nombre del archivo.
	rechazos := []struct {
		nombre   string
		archivo  []byte
		esperado int
	}{
		{"texto con nombre de imagen", []byte("esto no es una imagen"), http.StatusUnsupportedMediaType},
		{"archivo vacío", nil, http.StatusUnprocessableEntity},
		{"PNG cortado", original[:20], http.StatusUnprocessableEntity},
		{"más de 5 MB", make([]byte, limiteImagen+1), http.StatusRequestEntityTooLarge},
	}
	for _, c := range rechazos {
		estado, _ := subirImagen(t, ruta, c.archivo, "")
		r.linea("- subir %s → %d", c.nombre, estado)
		if estado != c.esperado {
			t.Errorf("subir %s: se esperaba %d y llegó %d", c.nombre, c.esperado, estado)
		}
	}
	vigente := leerImagen(t, urlAPI+ruta, "")
	r.linea("- después de los rechazos → %d · %s · mismos bytes: %t", vigente.estado, vigente.tipo, bytes.Equal(vigente.datos, nueva))

	// Eliminar es idempotente y deja al producto sin imagen.
	r.linea("- DELETE → %d", pedirJSON(t, http.MethodDelete, ruta, nil, nil))
	r.linea("- segundo DELETE → %d", pedirJSON(t, http.MethodDelete, ruta, nil, nil))
	r.linea("- GET después del DELETE → %d", leerImagen(t, urlAPI+ruta, "").estado)

	var final productoConImagen
	estado = pedirJSON(t, http.MethodGet, "/api/productos/"+p.ID, nil, &final)
	r.linea("- el producto sigue activo → %d · sin imagen: %t", estado, final.ImagenURL == "")
}

// productoConImagen es la parte del producto que interesa a esta sección. Un
// null del JSON queda como "".
type productoConImagen struct {
	ImagenURL string `json:"imagen_url"`
	ImagenAlt string `json:"imagen_alt"`
}

// respuestaImagen es lo que se revisa al leer una imagen.
type respuestaImagen struct {
	estado int
	tipo   string
	cache  string
	etag   string
	datos  []byte
}

// leerImagen pide la imagen sin token, porque es pública. Con etag, pregunta si
// cambió: si sigue igual, la API responde 304 sin mandar los bytes de nuevo.
func leerImagen(t *testing.T, url, etag string) respuestaImagen {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("petición inválida: %v", err)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := cliente.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	datos, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s: no se pudo leer la respuesta: %v", url, err)
	}
	return respuestaImagen{
		estado: resp.StatusCode,
		tipo:   resp.Header.Get("Content-Type"),
		cache:  resp.Header.Get("Cache-Control"),
		etag:   resp.Header.Get("ETag"),
		datos:  datos,
	}
}

// subirImagen envía el archivo como multipart/form-data, igual que un
// formulario web, con el token de administrador.
func subirImagen(t *testing.T, ruta string, archivo []byte, alt string) (int, productoConImagen) {
	t.Helper()

	var cuerpo bytes.Buffer
	formulario := multipart.NewWriter(&cuerpo)
	parte, err := formulario.CreateFormFile("archivo", "foto.png")
	if err != nil {
		t.Fatalf("no se pudo armar el formulario: %v", err)
	}
	if _, err := parte.Write(archivo); err != nil {
		t.Fatalf("no se pudo armar el formulario: %v", err)
	}
	if alt != "" {
		if err := formulario.WriteField("alt", alt); err != nil {
			t.Fatalf("no se pudo armar el formulario: %v", err)
		}
	}
	if err := formulario.Close(); err != nil {
		t.Fatalf("no se pudo armar el formulario: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, urlAPI+ruta, &cuerpo)
	if err != nil {
		t.Fatalf("petición inválida: %v", err)
	}
	req.Header.Set("Content-Type", formulario.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tokenAdmin)

	resp, err := cliente.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", ruta, err)
	}
	defer func() { _ = resp.Body.Close() }()

	var p productoConImagen
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			t.Fatalf("POST %s: respuesta no es JSON válido: %v", ruta, err)
		}
	}
	return resp.StatusCode, p
}

// cuadro genera una imagen de 2×2, suficiente para que sea un archivo válido.
func cuadro() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 128, B: 255, A: 255})
	return img
}

func imagenPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, cuadro()); err != nil {
		t.Fatalf("no se pudo generar el PNG: %v", err)
	}
	return b.Bytes()
}

func imagenJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, cuadro(), nil); err != nil {
		t.Fatalf("no se pudo generar el JPEG: %v", err)
	}
	return b.Bytes()
}
