package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var scanner = bufio.NewScanner(os.Stdin)

type Dolar struct {
	Moneda             string    `json:"moneda"`
	Casa               string    `json:"casa"`
	Nombre             string    `json:"nombre"`
	Compra             float64   `json:"compra"`
	Venta              float64   `json:"venta"`
	FechaActualizacion time.Time `json:"fechaActualizacion"`
}

func getDolarValue() float64 {
	url := "https://dolarapi.com/v1/dolares/oficial"

	resp, err := http.Get(url)
	if err != nil {
		fmt.Println("Error obteniendo cotización:", err)
		return 0
	}
	defer resp.Body.Close()

	var d Dolar
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		fmt.Println("Error decodificando API:", err)
		return 0
	}

	return d.Venta
}

func insertManager(db *sql.DB, name string, event string, caja *float64) {
	stmt, err := db.Prepare("INSERT INTO registro(encargado, fecha, evento, caja) VALUES(?, ?, ?, ?)")
	if err != nil {
		fmt.Println(err)
	}
	defer stmt.Close()

	_, err = stmt.Exec(name, time.Now(), event, caja)
	if err != nil {
		fmt.Println(err)
	}
	fmt.Printf("Encargado registrado: %s\n", name)
}

func insertOrder(db *sql.DB, client string, date time.Time, comboS int, comboD int, comboT int, flurby int, totalUSD float64, totalARS float64, cotizacion float64) {
	stmt, err := db.Prepare(`
    INSERT INTO ventas(cliente, fecha, comboS, comboD, comboT, flurby, totalUSD, totalARS, cotizacion)
    VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
`)
	if err != nil {
		fmt.Println(err)
	}
	defer stmt.Close()

	_, err = stmt.Exec(client, date, comboS, comboD, comboT, flurby, totalUSD, totalARS, cotizacion)
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println("Venta registrada")
}

func readString(prompt string) string {
	for {
		fmt.Print(prompt)
		scanner.Scan()
		text := strings.TrimSpace(scanner.Text())

		if text == "" {
			fmt.Println("Entrada vacía. Intente nuevamente.")
			continue
		}
		return text
	}
}

func readInt(prompt string) int {
	for {
		fmt.Print(prompt)
		var input string
		fmt.Scanln(&input)

		value, err := strconv.Atoi(input)
		if err != nil {
			fmt.Println("Entrada inválida, ingrese un número.")
			continue
		}
		return value
	}
}

func readYesNo(prompt string) string {
	for {
		fmt.Print(prompt)
		var input string
		fmt.Scanln(&input)

		input = strings.ToUpper(input)

		if input == "Y" || input == "N" {
			return input
		}

		fmt.Println("Entrada inválida. Ingrese Y o N.")
	}
}

func createOrder(db *sql.DB) {
	cotChan := make(chan float64)

	go func() {
		cotChan <- getDolarValue()
	}()

	comboS := 5
	comboD := 6
	comboT := 7
	flurby := 2

	clientName := readString("Ingrese nombre de cliente: ")
	comboSAmount := readInt("Cantidad combo Simple: ")
	comboDAmount := readInt("Cantidad combo Doble: ")
	comboTAmount := readInt("Cantidad combo Triple: ")
	flurbyAmount := readInt("Cantidad Flurby: ")

	cot := <-cotChan

	USDTotal := comboSAmount*comboS + comboDAmount*comboD + comboTAmount*comboT + flurbyAmount*flurby
	ARSTotal := float64(USDTotal) * cot
	fmt.Printf("Total del pedido de %s: $%.2f\n", clientName, ARSTotal)

	var payment int

	for {
		payment = readInt("Con cuánto abona?: ")

		if float64(payment) < ARSTotal || float64(payment) < 0 {
			fmt.Println("Monto insuficiente.")
			continue
		}

		break
	}

	if float64(payment) > ARSTotal {
		change := float64(payment) - ARSTotal
		fmt.Println("Vuelto para el cliente:", change)
	}

	confirmOrder := readYesNo("Confirmar pedido? Y/N: ")

	if confirmOrder == "Y" {
		insertOrder(db, clientName, time.Now(), comboSAmount, comboDAmount, comboTAmount, flurbyAmount, float64(USDTotal), ARSTotal, cot)
	} else {
		fmt.Println("\nPedido cancelado.")

	}

}

func managerOut(db *sql.DB, managerName string, shiftStart time.Time) {
	shiftEnd := time.Now()

	var sum sql.NullFloat64
	err := db.QueryRow(`
    SELECT SUM(totalARS)
    FROM ventas
    WHERE fecha >= ? AND fecha <= ?;
`, shiftStart, shiftEnd).Scan(&sum)

	if err != nil && err != sql.ErrNoRows {
		fmt.Println("Error obteniendo suma:", err)
	}
	var caja *float64
	if sum.Valid {
		caja = &sum.Float64
	} else {
		caja = nil
	}

	insertManager(db, managerName, "OUT", caja)

	if sum.Valid {
		fmt.Printf("Total recaudado por %s: $%.2f\n", managerName, sum.Float64)
	} else {
		fmt.Printf("Total recaudado por %s: sin ventas\n", managerName)
	}

}

func shiftChange(db *sql.DB, managerName string, shiftStart time.Time) (string, time.Time) {
	managerOut(db, managerName, shiftStart)

	newManager := readString("Ingrese nombre del nuevo encargad@: ")

	insertManager(db, newManager, "IN", nil)

	return newManager, time.Now()
}

func main() {
	db, err := sql.Open("sqlite3", "./hamburgueseria.db")

	if err != nil {
		fmt.Println("Error", err)
		return
	}

	defer db.Close()

	createVentasTableSQL := `
	CREATE TABLE IF NOT EXISTS ventas (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		cliente TEXT,
		fecha DATETIME,
		comboS INTEGER,
		comboD INTEGER,
		comboT INTEGER,
		flurby INTEGER,
		totalUSD REAL,
		totalARS REAL,
		cotizacion REAL
	);`
	_, err = db.Exec(createVentasTableSQL)
	if err != nil {
		fmt.Println(err)
	}

	createRegistroTableSQL := `
	CREATE TABLE IF NOT EXISTS registro (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		encargado TEXT,
 		fecha DATETIME,
  		evento TEXT,
   		caja REAL
	)
	`
	_, err = db.Exec(createRegistroTableSQL)
	if err != nil {
		fmt.Println(err)
	}

	fmt.Println("Bienvenido a Hamburguesas IT")
	managerName := readString("Ingrese su nombre encargad@: ")

	insertManager(db, managerName, "IN", nil)
	shiftStart := time.Now()

	for {
		option := readInt("1) Nuevo pedido  2) Cambio de turno  3) Apagar: ")
		switch option {
		case 1:
			createOrder(db)
		case 2:
			managerName, shiftStart = shiftChange(db, managerName, shiftStart)
		case 3:
			managerOut(db, managerName, shiftStart)
			fmt.Println("Sistema apagado.")
			return
		default:
			fmt.Println("Opción inválida.")
		}
	}
}
