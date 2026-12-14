package planner

// registerRoutes wires every page. Account-related routes live in routes_account.go,
// the task/calendar/habit/finance routes in routes_work.go.
func (a *App) registerRoutes() {
	a.routesAccount()
	a.routesWork()
}
