import { ref } from "vue";

export type Route = { name: "list" } | { name: "detail"; id: string } | { name: "settings" };

export function parseHash(hash: string): Route {
  const path = hash.replace(/^#\/?/, "");
  const [head, tail] = path.split("/");
  if (head === "settings") {
    return { name: "settings" };
  }
  if (head === "detail" && tail) {
    return { name: "detail", id: decodeURIComponent(tail) };
  }
  return { name: "list" };
}

export function routeToHash(route: Route): string {
  switch (route.name) {
    case "detail":
      return `#/detail/${encodeURIComponent(route.id)}`;
    case "settings":
      return "#/settings";
    default:
      return "#/";
  }
}

export const route = ref<Route>(typeof window === "undefined" ? { name: "list" } : parseHash(window.location.hash));

export function navigate(next: Route): void {
  route.value = next;
  if (typeof window !== "undefined" && window.location.hash !== routeToHash(next)) {
    window.location.hash = routeToHash(next);
  }
}

export function startRouter(): () => void {
  const onChange = () => {
    route.value = parseHash(window.location.hash);
  };
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}
