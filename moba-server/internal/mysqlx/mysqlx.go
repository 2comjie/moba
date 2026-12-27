package mysqlx

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	// 1062 对应 MySQL ER_DUP_ENTRY 主键或唯一索引冲突
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
