package api

import "net/http"

// registerRoutes is the list of operations of the API. Every one of them is
// in openapi.yaml (TestOpenAPIMatchesRoutes).
func (a *api) registerRoutes() {
	const (
		get    = http.MethodGet
		post   = http.MethodPost
		patch  = http.MethodPatch
		put    = http.MethodPut
		delete = http.MethodDelete
	)

	a.handle(get, "/auth/config", Public, a.authConfig)
	a.handle(post, "/auth/register", Public, a.register)
	a.handle(post, "/auth/login", Public, a.login)
	a.handle(post, "/auth/logout", Public, a.logout)

	a.handle(get, "/me", Data, a.getMe)
	a.handle(patch, "/me", Session, a.patchMe)
	a.handle(delete, "/me", Session, a.deleteMe)
	a.handle(post, "/me/password", Session, a.changePassword)
	a.handle(get, "/me/avatar", Data, a.getAvatar)
	a.handle(put, "/me/avatar", Session, a.putAvatar)
	a.handle(delete, "/me/avatar", Session, a.deleteAvatar)

	a.handle(get, "/push/key", Data, a.pushKey)
	a.handle(get, "/push/subscriptions", Data, a.listPushSubscriptions)
	a.handle(post, "/push/subscriptions", Session, a.createPushSubscription)
	a.handle(delete, "/push/subscriptions/{id}", Session, a.deletePushSubscription)

	a.handle(get, "/tokens", Session, a.listTokens)
	a.handle(post, "/tokens", Session, a.createToken)
	a.handle(delete, "/tokens/{id}", Session, a.deleteToken)

	a.handle(get, "/users", Admin, a.listUsers)
	a.handle(post, "/users", Admin, a.createUser)
	a.handle(patch, "/users/{id}", Admin, a.patchUser)
	a.handle(delete, "/users/{id}", Admin, a.deleteUser)
	a.handle(get, "/settings/registration", Admin, a.getRegistration)
	a.handle(patch, "/settings/registration", Admin, a.patchRegistration)

	a.handle(get, "/accounts", Data, a.listAccounts)
	a.handle(post, "/accounts", Data, a.createAccount)
	a.handle(get, "/accounts/{id}", Data, a.getAccount)
	a.handle(patch, "/accounts/{id}", Data, a.patchAccount)
	a.handle(delete, "/accounts/{id}", Data, a.deleteAccount)
	a.handle(get, "/accounts/{id}/valuations", Data, a.listValuations)
	a.handle(post, "/accounts/{id}/valuations", Data, a.createValuation)
	a.handle(patch, "/valuations/{id}", Data, a.patchValuation)
	a.handle(delete, "/valuations/{id}", Data, a.deleteValuation)

	a.handle(get, "/categories", Data, a.listCategories)
	a.handle(post, "/categories", Data, a.createCategory)
	a.handle(patch, "/categories/{id}", Data, a.patchCategory)
	a.handle(post, "/categories/{id}/delete", Data, a.deleteCategory)

	a.handle(get, "/merchants", Data, a.listMerchants)
	a.handle(post, "/merchants", Data, a.createMerchant)
	a.handle(patch, "/merchants/{id}", Data, a.patchMerchant)
	a.handle(delete, "/merchants/{id}", Data, a.deleteMerchant)
	a.handle(post, "/merchants/{id}/merge", Data, a.mergeMerchant)

	a.handle(get, "/transactions", Data, a.listTransactions)
	a.handle(post, "/transactions", Data, a.createTransaction)
	a.handle(post, "/transactions/batch", Data, a.createTransactionBatch)
	a.handle(get, "/transactions/{id}", Data, a.getTransaction)
	a.handle(patch, "/transactions/{id}", Data, a.patchTransaction)
	a.handle(delete, "/transactions/{id}", Data, a.deleteTransaction)

	a.handle(get, "/owed", Data, a.listOwed)
	a.handle(post, "/owed/receive", Data, a.receiveOwed)
	a.handle(post, "/owed/{id}/link", Data, a.linkOwed)
	a.handle(post, "/owed/{id}/forgive", Data, a.forgiveOwed)

	a.handle(post, "/splits", Data, a.createSplit)
	a.handle(get, "/splits/{id}", Data, a.getSplit)
	a.handle(patch, "/splits/{id}", Data, a.patchSplit)
	a.handle(delete, "/splits/{id}", Data, a.deleteSplit)

	a.handle(get, "/transfers", Data, a.listTransfers)
	a.handle(post, "/transfers", Data, a.createTransfer)
	a.handle(get, "/transfers/{id}", Data, a.getTransfer)
	a.handle(patch, "/transfers/{id}", Data, a.patchTransfer)
	a.handle(delete, "/transfers/{id}", Data, a.deleteTransfer)

	a.handle(get, "/budgets", Data, a.listBudgets)
	a.handle(post, "/budgets", Data, a.createBudget)
	a.handle(patch, "/budgets/{id}", Data, a.patchBudget)
	a.handle(delete, "/budgets/{id}", Data, a.deleteBudget)
	a.handle(get, "/budgets/{id}/history", Data, a.budgetHistory)

	a.handle(get, "/events", Data, a.listEvents)
	a.handle(post, "/events", Data, a.createEvent)
	a.handle(get, "/events/{id}", Data, a.getEvent)
	a.handle(patch, "/events/{id}", Data, a.patchEvent)
	a.handle(delete, "/events/{id}", Data, a.deleteEvent)
	a.handle(post, "/events/{id}/transactions", Data, a.addToEvent)

	a.handle(get, "/goals", Data, a.listGoals)
	a.handle(post, "/goals", Data, a.createGoal)
	a.handle(get, "/goals/{id}", Data, a.getGoal)
	a.handle(patch, "/goals/{id}", Data, a.patchGoal)
	a.handle(delete, "/goals/{id}", Data, a.deleteGoal)
	a.handle(get, "/goals/{id}/moves", Data, a.listGoalMoves)
	a.handle(post, "/goals/{id}/moves", Data, a.createGoalMove)
	a.handle(delete, "/goal-moves/{id}", Data, a.deleteGoalMove)

	a.handle(get, "/recurring", Data, a.listSeries)
	a.handle(post, "/recurring", Data, a.createSeries)
	a.handle(get, "/recurring/costs", Data, a.recurringCosts)
	a.handle(get, "/recurring/{id}", Data, a.getSeries)
	a.handle(patch, "/recurring/{id}", Data, a.patchSeries)
	a.handle(delete, "/recurring/{id}", Data, a.deleteSeries)
	a.handle(get, "/recurring/{id}/occurrences", Data, a.listOccurrences)
	a.handle(post, "/recurring/{id}/occurrences", Data, a.postOccurrence)
	a.handle(post, "/occurrences/{id}/confirm", Data, a.confirmOccurrence)
	a.handle(post, "/occurrences/{id}/skip", Data, a.skipOccurrence)

	a.handle(get, "/reports/summary", Data, a.reportSummary)
	a.handle(get, "/reports/categories", Data, a.reportCategories)
	a.handle(get, "/reports/cashflow", Data, a.reportCashflow)
	a.handle(get, "/reports/movements", Data, a.reportMovements)
	a.handle(get, "/reports/net-worth", Data, a.reportNetWorth)
	a.handle(get, "/reports/investments", Data, a.reportInvestments)
	a.handle(get, "/reports/year", Data, a.reportYear)
	a.handle(get, "/reports/years", Data, a.reportYears)
	a.handle(get, "/reports/budgets", Data, a.reportBudgets)
	a.handle(get, "/reports/budgets/suggestion", Data, a.reportBudgetSuggestion)

	a.handle(get, "/export", Data, a.export)
	a.handle(post, "/import", Data, a.importDoc)
}
