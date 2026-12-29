// Command arena serves the offline practice dashboard. No game client is needed.
package main

import (
	"flag"
	"fmt"
	"log"

	"wizoracle/internal/debuglog"
	"wizoracle/internal/server"
)

func main() {
	port := flag.Int("port", 7357, "local dashboard port")
	combatdbPath := flag.String("combatdb", "", "combatdb JSON/gzip from buildcombatdb (default: $WIZORACLE_COMBATDB, then ./combatdb.json.gz, ./.cache/combatdb.json.gz, exe-dir and user-cache variants)")
	logDir := flag.String("logdir", "logs", "directory for diagnostic log files (empty disables file logging)")
	flag.Parse()
	if sess, err := debuglog.Init(*logDir, "arena"); err == nil && sess != nil {
		defer sess.Close()
		debuglog.Info("boot", "arena starting on port %d (logs: %s)", *port, sess.Dir)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	fmt.Println("Duel Oracle - practice arena: press Ctrl+C to quit.")

	srv := server.New(addr)
	db, path, err := server.LoadSpellDB(srv, *combatdbPath)
	switch {
	case err != nil:
		// An explicitly requested database that fails to load is a usage
		// error worth a nonzero exit; auto-detection absence never is.
		if *combatdbPath != "" {
			log.Fatalf("combatdb: %v", err)
		}
		log.Printf("combatdb: %v (continuing with classic practice data)", err)
	case db == nil:
		fmt.Println("combatdb: not found; classic practice data active (see /api/combatdb/status for searched paths)")
	default:
		fmt.Printf("combatdb: %d spells loaded from %s\n", len(db.Database.Spells), path)
	}
	log.Fatal(srv.RunDemo())
}
