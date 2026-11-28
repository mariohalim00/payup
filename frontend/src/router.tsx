import { createRootRoute, createRoute, createRouter, Outlet } from "@tanstack/react-router"
import App from "./App"
import GroupPage from "./pages/GroupPage"

const rootRoute = createRootRoute({
  component: () => (
    <div className="min-h-dvh">
      <a href="#main-content" className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-[100] focus:rounded-md focus:bg-background focus:px-4 focus:py-2">
        Skip to main content
      </a>
      <Outlet />
    </div>
  ),
})

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: App,
})

const groupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/groups/$groupId",
  component: GroupPage,
})

export const routeTree = rootRoute.addChildren([indexRoute, groupRoute])
export const router = createRouter({ routeTree })

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}
