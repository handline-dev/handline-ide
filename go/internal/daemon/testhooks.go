package daemon

import (
	"database/sql"
	"github.com/handline/handline/go/protocol/rpc"
)

var testAccountFault func(*rpc.Server, string)
var testLoginFolder func(*rpc.Server, *sql.DB)
