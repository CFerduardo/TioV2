import "@fontsource-variable/montserrat";
import "@fontsource-variable/geist-mono";
import "./styles/globals.css";

import { QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ApiError, isUnauthorized } from "./api/client";
import { meQuery } from "./lib/session";
import { routeTree } from "./routeTree.gen";

const queryClient = new QueryClient({
  queryCache: new QueryCache({
    // Si la sesión vence en medio del trabajo, cualquier consulta lleva al inicio de sesión.
    onError: (error, query) => {
      if (isUnauthorized(error) && query.queryKey[0] !== "me") {
        queryClient.setQueryData(meQuery.queryKey, null);
        void router.navigate({ to: "/login", search: { volver: router.state.location.href } });
      }
    },
  }),
  defaultOptions: {
    queries: {
      retry: (count, error) => !(error instanceof ApiError && error.status > 0 && error.status < 500) && count < 2,
      refetchOnWindowFocus: false,
    },
  },
});

const router = createRouter({ routeTree, context: { queryClient }, defaultPreload: "intent", scrollRestoration: true });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
