//go:build bench

package runner

import "github.com/handline/handline/go/internal/benchaccount"

func init() { testAccountFault = benchaccount.Register }
