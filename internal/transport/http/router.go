package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"project-management-platform/internal/transport/http/handler"
	custommw "project-management-platform/internal/transport/http/middleware"
	transportws "project-management-platform/internal/transport/websocket"
)

func NewRouter(h *handler.Handler, hub *transportws.Hub, tokenVerifier custommw.TokenVerifier) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)
	r.Use(custommw.UserContext(tokenVerifier))

	r.Get("/health", h.Health)
	r.With(custommw.RequireAuth()).Get("/ws", transportws.HandleWS(hub))

	r.Route("/api", func(api chi.Router) {
		api.Post("/auth/register", h.Register)
		api.Post("/auth/login", h.Login)

		api.Group(func(protected chi.Router) {
			protected.Use(custommw.RequireAuth())

			protected.Post("/projects", h.CreateProject)
			protected.Get("/projects/{id}/board", h.GetBoard)
			protected.Post("/projects/{id}/issues", h.CreateIssue)
			protected.Get("/projects/{id}/issues", h.ListIssues)
			protected.Post("/projects/{id}/sprints", h.CreateSprint)
			protected.Get("/projects/{id}/sprints", h.ListSprints)
			protected.Get("/projects/{id}/activity", h.ListActivity)

			protected.Patch("/issues/{id}", h.UpdateIssue)
			protected.Post("/issues/{id}/transitions", h.TransitionIssue)
			protected.Get("/issues/{id}/comments", h.ListComments)
			protected.Post("/issues/{id}/comments", h.AddComment)
			protected.Post("/issues/{id}/watch", h.WatchIssue)
			protected.Delete("/issues/{id}/watch", h.UnwatchIssue)

			protected.Post("/sprints/{id}/start", h.StartSprint)
			protected.Post("/sprints/{id}/complete", h.CompleteSprint)
			protected.Patch("/sprints/{id}", h.UpdateSprint)
			protected.Delete("/sprints/{id}", h.DeleteSprint)

			protected.Get("/search", h.SearchIssues)
			protected.Get("/notifications", h.ListNotifications)
			protected.Post("/notifications/{id}/read", h.MarkNotificationRead)
		})
	})
	return r
}
