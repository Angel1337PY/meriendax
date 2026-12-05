package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestMunecosMonthOrders(t *testing.T) {
	a := newTestApp(t)
	carla := a.login("Carla", true)
	collector := a.opsUserID("Carla")
	ana := a.createUser("Ana", false)
	beto := a.createUser("Beto", false)
	month := time.Now().In(Asuncion).Format("2006-01") + "-02 10:00:00"
	round := func(status, created string) int64 {
		id := a.opsRound(collector, status)
		a.S.DB.MustExec("UPDATE rounds SET created_at=? WHERE id=?", created, id)
		return id
	}
	r1, r2, r3 := round("closed", month), round("open", month), round("closed", month)
	a.opsOrder(r1, ana, "", "active", 0)
	a.opsOrder(r2, ana, "", "active", 0)
	a.opsOrder(r3, ana, "", "cancelled", 0)                                  // cancelado: no cuenta
	a.opsOrder(round("cancelled", month), ana, "", "active", 0)              // recepción cancelada: no cuenta
	a.opsOrder(round("closed", "2000-01-05 10:00:00"), ana, "", "active", 0) // otro mes
	a.opsOrder(r1, beto, "", "active", 0)
	a.opsOrder(r1, nil, "Invitada", "active", 0) // invitados sin cuenta: no tienen muñeco

	res := carla.get(munecosPath)
	if res.Code != http.StatusOK || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("muñecos: %d %s", res.Code, res.Header.Get("Content-Type"))
	}
	var got munecosData
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Me != collector {
		t.Fatalf("cuenta actual: %d", got.Me)
	}
	want := map[string]int64{"Ana": 2, "Beto": 1, "Carla": 0}
	if len(got.People) != len(want) {
		t.Fatalf("personas: %+v", got.People)
	}
	for _, p := range got.People {
		if want[p.Name] != p.Orders {
			t.Fatalf("pedidos del mes de %s: %d, se esperaban %d", p.Name, p.Orders, want[p.Name])
		}
	}

	// Sin sesión no hay datos; la pantalla los muestra solo con la sesión iniciada.
	if res := a.newClient().get(munecosPath); res.Code == http.StatusOK {
		t.Fatal("los muñecos se ven sin sesión")
	}
	mustContain(t, carla.get("/").Body, `id="munecos"`)
}
