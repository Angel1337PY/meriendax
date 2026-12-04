package app

import "net/http"

// User es la cuenta con sesión iniciada.
type User struct {
	ID        int64  `db:"id"`
	Name      string `db:"name"`
	IsAdmin   bool   `db:"is_admin"`
	AuthToken string `db:"auth_token"`
	// MustChange: la cuenta ingresó con la contraseña inicial y tiene que cambiarla.
	MustChange bool `db:"must_change_password"`
}

// CurrentUser devuelve la cuenta de la solicitud o nil.
func CurrentUser(r *http.Request) *User {
	u, _ := r.Context().Value(keyUser).(*User)
	return u
}

// Round es una recepción de pedidos.
type Round struct {
	ID            int64   `db:"id"`
	CollectorID   int64   `db:"collector_id"`
	VenueID       int64   `db:"venue_id"`
	VenueName     string  `db:"venue_name"`
	Status        string  `db:"status"`
	CreatedAt     string  `db:"created_at"`
	EndedAt       *string `db:"ended_at"`
	Observation   string  `db:"observation"`
	CollectorName string  `db:"collector_name"`
}

// Order es un pedido individual (de una cuenta o de un invitado).
type Order struct {
	ID                   int64   `db:"id"`
	RoundID              int64   `db:"round_id"`
	UserID               *int64  `db:"user_id"`
	Notes                string  `db:"notes"`
	PaidAmount           int64   `db:"paid_amount"`
	PaymentMethod        string  `db:"payment_method"`
	UpdatedAt            string  `db:"updated_at"`
	Status               string  `db:"status"`
	CancelledAt          *string `db:"cancelled_at"`
	CancelledBy          *int64  `db:"cancelled_by"`
	GuestName            string  `db:"guest_name"`
	GuestTokenHash       *string `db:"guest_token_hash"`
	GuestIP              string  `db:"guest_ip"`
	GuestComputer        string  `db:"guest_computer"`
	GuestComputerSource  string  `db:"guest_computer_source"`
	GuestSuggestedUserID *int64  `db:"guest_suggested_user_id"`
	GuestLinkStatus      string  `db:"guest_link_status"`
	GuestReviewedBy      *int64  `db:"guest_reviewed_by"`
	GuestReviewedAt      *string `db:"guest_reviewed_at"`
	GuestCreatedAt       *string `db:"guest_created_at"`
}

// OrderItem es una línea de un pedido, con nombre y precio históricos.
type OrderItem struct {
	ID          int64  `db:"id"`
	OrderID     int64  `db:"order_id"`
	ProductID   int64  `db:"product_id"`
	ProductName string `db:"product_name"`
	UnitPrice   int64  `db:"unit_price"`
	Quantity    int64  `db:"quantity"`
}

// Product es un artículo del catálogo.
type Product struct {
	ID          int64  `db:"id"`
	VenueID     int64  `db:"venue_id"`
	Name        string `db:"name"`
	Description string `db:"description"`
	Category    string `db:"category"`
	UnitPrice   int64  `db:"unit_price"`
	Active      bool   `db:"active"`
	HasPhoto    bool   `db:"has_photo"`
}

// Venue es un local.
type Venue struct {
	ID     int64  `db:"id"`
	Name   string `db:"name"`
	Active bool   `db:"active"`
}
