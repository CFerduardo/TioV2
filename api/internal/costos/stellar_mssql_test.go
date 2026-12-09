package costos

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/microsoft/go-mssqldb"
)

// Prueba de las consultas contra un SQL Server de verdad con tablas que imitan las de Stellar.
// Solo corre con TIO_TEST_MSSQL (por ejemplo sqlserver://sa:clave@localhost:1433?database=master).
func TestStellarMSSQL(t *testing.T) {
	dsn := os.Getenv("TIO_TEST_MSSQL")
	if dsn == "" {
		t.Skip("TIO_TEST_MSSQL no definido")
	}
	ctx := context.Background()
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Las columnas de TR_PENDIENTE_PROD salen de la propia consulta, así la prueba sigue a sqlPendiente.
	lista := sqlPendiente[strings.Index(sqlPendiente, "(")+1 : strings.Index(sqlPendiente, ")")]
	var cols []string
	for _, c := range strings.Split(lista, ",") {
		c = strings.TrimSpace(c)
		tipo := "NVARCHAR(200) NULL"
		switch {
		case c == "c_FileImagen":
			tipo = "IMAGE NULL"
		case strings.HasPrefix(c, "n_"):
			tipo = "FLOAT NULL"
		}
		cols = append(cols, c+" "+tipo)
	}
	def := strings.Join(cols, ", ")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q[:min(len(q), 60)], err)
		}
	}
	exec(`DROP TABLE IF EXISTS MA_PRODUCTOS; DROP TABLE IF EXISTS TR_PENDIENTE_PROD; DROP TABLE IF EXISTS MA_PROMOCION`)
	exec(`CREATE TABLE MA_PRODUCTOS (` + def + `)`)
	exec(`CREATE TABLE TR_PENDIENTE_PROD (` + def + `)`)
	exec(`CREATE TABLE MA_PROMOCION (c_Codigo NVARCHAR(30), Descripcion NVARCHAR(100), f_Final DATETIME)`)

	imagen := []byte{0xFF, 0x00, 0xD8, 0x00, 0xFF, 0x00, 0xE0, 0x00, 0xAC, 0x20, 0x41, 0x00}
	exec(`INSERT INTO MA_PRODUCTOS (c_Codigo, c_Codigo_Base, c_Descri, c_Marca, n_CostoAct, n_Precio1, n_Impuesto1, c_FileImagen) VALUES
		('RPDA001', 'RPDA001', N'Camiseta', 'TIO', 1, 5, 16, @img),
		('RPDA001-S', 'RPDA001', N'Camiseta S', 'TIO', 1, 5, 16, NULL),
		('RPDA001-M', 'RPDA001', N'Camiseta M', 'TIO', 1, 5, 16, NULL),
		('12345', '', N'Taza', NULL, 2, 4, 16, NULL)`, sql.Named("img", imagen))
	exec(`INSERT INTO MA_PROMOCION VALUES ('RPDA001-M', N'Promo vigente', DATEADD(day, 3, GETDATE())), ('12345', N'Promo vencida', DATEADD(day, -3, GETDATE()))`)

	prods, err := leerProductos(ctx, db, []string{"RPDA001", "12345", "NOEXISTE"})
	if err != nil {
		t.Fatal(err)
	}
	if len(prods) != 2 || !prods["RPDA001"].ConImagen || prods["12345"].ConImagen || prods["12345"].Precio != 4 {
		t.Fatalf("productos = %+v", prods)
	}
	hijos, err := leerHijos(ctx, db, []string{"RPDA001"})
	if err != nil || len(hijos["RPDA001"]) != 3 {
		t.Fatalf("hijos = %v, %v", hijos, err)
	}
	promos, err := leerPromociones(ctx, db, []string{"RPDA001", "RPDA001-M", "12345"})
	if err != nil || len(promos) != 1 || promos["RPDA001-M"] != "Promo vigente" {
		t.Fatalf("promociones = %v, %v", promos, err)
	}
	imgs, err := leerImagenes(ctx, db, []string{"RPDA001", "12345"})
	if err != nil || len(imgs) != 1 || !bytes.Equal(imgs["RPDA001"], []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x80, 0x41}) {
		t.Fatalf("imágenes = % X, %v", imgs["RPDA001"], err)
	}

	items := []ItemAplicar{
		{Codigo: "RPDA001", Costo: 2, Precio: 9.5, Impuesto: 16, Padre: true},
		{Codigo: "12345", Costo: 3, Precio: 7, Impuesto: 0},
		{Codigo: "SOLOENCENTRAL", Costo: 1, Precio: 2, Impuesto: 16},
	}
	p, f, err := escribir(ctx, db, items, true)
	if err != nil {
		t.Fatal(err)
	}
	if p != 2 || f != 4 {
		t.Errorf("productos, filas = %d, %d; want 2, 4", p, f)
	}
	var mal int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM MA_PRODUCTOS WHERE c_Codigo LIKE 'RPDA001%' AND NOT (
		n_CostoAct = 2 AND n_CostoAnt = 2 AND n_CostoPro = 2 AND n_CostoRep = 2 AND n_Precio1 = 9.5 AND n_Precio2 = 9.5 AND n_Precio3 = 9.5 AND n_Impuesto1 = 16)`).Scan(&mal); err != nil || mal != 0 {
		t.Errorf("variantes sin actualizar = %d, %v", mal, err)
	}
	var pend int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM TR_PENDIENTE_PROD WHERE n_Precio1 IN (9.5, 7)`).Scan(&pend); err != nil || pend != 2 {
		t.Errorf("pendientes = %d, %v", pend, err)
	}

	// Un error a mitad de lote deshace todo lo escrito en ese servidor.
	exec(`DROP TABLE TR_PENDIENTE_PROD`)
	if _, _, err := escribir(ctx, db, []ItemAplicar{{Codigo: "12345", Costo: 9, Precio: 99, Impuesto: 16}}, true); err == nil {
		t.Fatal("se esperaba error sin TR_PENDIENTE_PROD")
	}
	var precio float64
	if err := db.QueryRowContext(ctx, `SELECT n_Precio1 FROM MA_PRODUCTOS WHERE c_Codigo = '12345'`).Scan(&precio); err != nil || precio != 7 {
		t.Errorf("tras el error el precio = %v, want 7 (sin cambios)", precio)
	}
	exec(`DROP TABLE IF EXISTS MA_PRODUCTOS; DROP TABLE IF EXISTS MA_PROMOCION`)
}
