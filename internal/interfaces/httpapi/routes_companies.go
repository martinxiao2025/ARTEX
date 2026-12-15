package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerCompaniesRoutes registers the companies routes on mux.
func (s *Server) registerCompaniesRoutes(mux *apiMux) {
	// company system
	s.handle(mux, "GET /api/companies", perm.Authenticated, s.listCompanies)
	s.handle(mux, "POST /api/companies", perm.Authenticated, s.createCompany)
	s.handle(mux, "GET /api/companies/{id}", perm.Authenticated, s.getCompany)
	s.handle(mux, "DELETE /api/companies/{id}", perm.Authenticated, s.deleteCompany)
	s.handle(mux, "POST /api/companies/{id}/scope", perm.Authenticated, s.addCompanyScope)
	s.handle(mux, "POST /api/companies/reattribute", perm.Authenticated, s.reattribute)
}
