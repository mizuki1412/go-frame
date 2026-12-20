package sqlkit

// 注册 database/sql 驱动，业务应用无需再 blank import。
// getDataSourceName 只负责拼 DSN，驱动注册必须先于 sqlx.Open/MustOpen 发生；
// 放在包内保证只要用了 sqlkit，对应驱动就已注册。
import (
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
)
