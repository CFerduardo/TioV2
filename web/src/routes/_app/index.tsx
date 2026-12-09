import { createFileRoute } from "@tanstack/react-router";
import { InicioBento } from "@/components/ui/inicio-bento";

export const Route = createFileRoute("/_app/")({ component: InicioBento });
