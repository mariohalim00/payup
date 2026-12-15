import { createRootRoute, createRoute, createRouter, Outlet, useRouterState } from "@tanstack/react-router"
import { useQuery } from "@tanstack/react-query"
import App from "./App"
import { api } from "./api"
import GroupPage from "./pages/GroupPage"
import AccountPage from "./pages/AccountPage"
import DocsPage from "./pages/DocsPage"
import InvitePage from "./pages/InvitePage"
import LoginPage from "./pages/LoginPage"
import { Skeleton } from "@/components/ui/skeleton"

function RootLayout() {
  const location = useRouterState({ select: (state) => state.location })
  const isDocs = location.pathname === "/docs"
  const isLogin = location.pathname === "/login"
  const account = useQuery({
    queryKey: ["account"],
    queryFn: api.me,
    enabled: !isDocs,
    retry: false,
  })

  if (isDocs) return <Outlet />
  if (isLogin && account.data) return <App />
  if (isLogin && account.isError) return <Outlet />
  if (account.isLoading) {
    return (
      <main className="mx-auto flex min-h-dvh max-w-lg flex-col justify-center px-4">
        <Skeleton className="h-56 rounded-xl" />
      </main>
    )
  }
  if (account.isError) {
    return <LoginPage returnTo={window.location.pathname + window.location.search} />
  }
  return <Outlet />
}

const rootRoute = createRootRoute({
  component: () => (
    <div className="min-h-dvh">
      <a href="#main-content" className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-[100] focus:rounded-md focus:bg-background focus:px-4 focus:py-2">
        Skip to main content
      </a>
      <RootLayout />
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

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: () => <LoginPage />,
})

const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/invite/$token",
  component: InvitePage,
})

const accountRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/account",
  component: AccountPage,
})

const docsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/docs",
  component: DocsPage,
})

export const routeTree = rootRoute.addChildren([indexRoute, groupRoute, loginRoute, inviteRoute, accountRoute, docsRoute])
export const router = createRouter({ routeTree })

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}
