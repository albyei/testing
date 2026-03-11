package main

import (
	"fmt"
	"log"
	"trimly/pkg/database"

	"github.com/joho/godotenv"
)

func main() {
	// Load .env (PENTING!)
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	// Connect to database
	database.InitDB()

	log.Println("=== Cleanup: Hapus Data Seeding Lama ===")

	// 1. Hapus plan features lama (jika ada)
	result := database.DB.Exec("DELETE FROM plan_features WHERE 1=1")
	if result.Error != nil {
		log.Printf("Warning: Gagal menghapus plan_features: %v\n", result.Error)
	} else {
		rowsAffected := result.RowsAffected
		log.Printf("✅ Terhapus %d baris dari plan_features\n", rowsAffected)
	}

	// 2. Hapus subscription plans lama
	result = database.DB.Exec("DELETE FROM subscription_plans WHERE id IN (1, 2, 3)")
	if result.Error != nil {
		log.Printf("Warning: Gagal menghapus subscription_plans: %v\n", result.Error)
	} else {
		rowsAffected := result.RowsAffected
		log.Printf("✅ Terhapus %d baris dari subscription_plans\n", rowsAffected)
	}

	// 3. Hapus tenant subscriptions yang merujuk ke plan yang dihapus
	result = database.DB.Exec("DELETE FROM tenant_subscriptions WHERE plan_id IN (1, 2, 3)")
	if result.Error != nil {
		log.Printf("Warning: Gagal menghapus tenant_subscriptions: %v\n", result.Error)
	} else {
		rowsAffected := result.RowsAffected
		log.Printf("✅ Terhapus %d baris dari tenant_subscriptions\n", rowsAffected)
	}

	fmt.Println("\n✅ Cleanup selesai!")
	fmt.Println("Sekarang jalankan: go run cmd/api/main.go")
}
