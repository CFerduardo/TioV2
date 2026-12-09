import {
  BadgeDollarSign,
  Boxes,
  Building2,
  ClipboardList,
  FileSpreadsheet,
  History,
  Landmark,
  PackageSearch,
  Receipt,
  RefreshCcw,
  ScanBarcode,
  ShieldCheck,
  ShoppingCart,
  Store,
  Tags,
  Truck,
  Users,
  Wallet,
  type LucideIcon, DatabaseZap } from "lucide-react";

export type AreaId = "inventario" | "ventas" | "compras" | "costos" | "tributos" | "sedes" | "admin";

export interface Area {
  id: AreaId;
  nombre: string;
  descripcion: string;
  /** Token CSS del color del área. */
  color: string;
  icon: LucideIcon;
}

export interface Modulo {
  id: string;
  area: AreaId;
  nombre: string;
  descripcion: string;
  permiso: string;
  icon: LucideIcon;
  /** Ruta en la app cuando ya está disponible; sin ruta = todavía en desarrollo. */
  ruta?: string;
}

export const AREAS: Area[] = [
  { id: "inventario", nombre: "Inventario", descripcion: "Recepciones, existencias y reposición por tienda", color: "var(--area-inventario)", icon: Boxes },
  { id: "ventas", nombre: "Ventas", descripcion: "Ventas detalladas, efectividad POS y pagos Cashea", color: "var(--area-ventas)", icon: ShoppingCart },
  { id: "compras", nombre: "Compras", descripcion: "Reposición de la lista de compras en todas las sedes", color: "var(--area-compras)", icon: Truck },
  { id: "costos", nombre: "Costos y precios", descripcion: "Cambios de precio con validación y ficha de productos", color: "var(--area-costos)", icon: Tags },
  { id: "tributos", nombre: "Tributos", descripcion: "Cierres tributarios consolidados", color: "var(--area-tributos)", icon: Landmark },
  { id: "sedes", nombre: "Sedes", descripcion: "Conectividad de las tiendas, Central e Importadora", color: "var(--area-sedes)", icon: Building2 },
  { id: "admin", nombre: "Administración", descripcion: "Usuarios, roles y auditoría", color: "var(--area-admin)", icon: ShieldCheck },
];

export const MODULOS: Modulo[] = [
  { id: "yaguara", area: "inventario", nombre: "Recepciones Yaguara", descripcion: "Recepciones del almacén Yaguara por rango de fechas", permiso: "inventario.yaguara", icon: Truck, ruta: "/reporte/yaguara" },
  { id: "recepciones", area: "inventario", nombre: "Recepciones de tiendas", descripcion: "Mercancía recibida en cada tienda", permiso: "inventario.tiendas", icon: Store, ruta: "/reporte/recepciones" },
  { id: "existencias", area: "inventario", nombre: "Inventario por tienda", descripcion: "Movimientos de inventario de una sede", permiso: "inventario.existencias", icon: ClipboardList, ruta: "/reporte/existencias" },
  { id: "stock", area: "inventario", nombre: "Stock por departamento", descripcion: "Existencias actuales filtradas por departamento", permiso: "inventario.stock", icon: PackageSearch, ruta: "/reporte/stock" },
  { id: "reposicion", area: "inventario", nombre: "Sugerido de reposición", descripcion: "Productos agotados o con stock bajo por sede", permiso: "inventario.reposicion", icon: RefreshCcw, ruta: "/reporte/reposicion" },
  { id: "detalladas", area: "ventas", nombre: "Ventas detalladas", descripcion: "Detalle de ventas por sede en USD o VES", permiso: "ventas.detalladas", icon: FileSpreadsheet, ruta: "/reporte/detalladas" },
  { id: "pos", area: "ventas", nombre: "Efectividad POS", descripcion: "Rendimiento de los puntos de venta de todas las sedes", permiso: "ventas.pos", icon: Receipt, ruta: "/reporte/pos" },
  { id: "cashea", area: "ventas", nombre: "Pagos Cashea", descripcion: "Totales cobrados con Cashea por sede", permiso: "ventas.cashea", icon: Wallet, ruta: "/reporte/cashea" },
  { id: "compras", area: "compras", nombre: "Reposición de compras", descripcion: "Stock y sugerido de la lista de compras, por sede y consolidado", permiso: "compras.reposicion", icon: ShoppingCart, ruta: "/reporte/compras" },
  { id: "precios", area: "costos", nombre: "Actualización de precios", descripcion: "Carga, valida y aplica cambios de precio en Central e Importadora", permiso: "costos.precios", icon: BadgeDollarSign, ruta: "/costos/precios" },
  { id: "catalogo", area: "costos", nombre: "Ficha de productos", descripcion: "Productos con imagen, costo y precio desde una lista de códigos", permiso: "costos.catalogo", icon: ScanBarcode, ruta: "/costos/fichas" },
  { id: "cierres", area: "tributos", nombre: "Cierres tributarios", descripcion: "Consolidado tributario de todas las tiendas", permiso: "tributos.cierres", icon: Landmark, ruta: "/reporte/cierres" },
  { id: "estado-sedes", area: "sedes", nombre: "Estado de sedes", descripcion: "Qué sedes responden ahora y con qué latencia", permiso: "sedes.ver", icon: Building2, ruta: "/sedes" },
  { id: "cargas", area: "sedes", nombre: "Carga nocturna", descripcion: "Qué datos de cada tienda ya están en el sistema y qué se está reintentando", permiso: "sedes.ver", icon: DatabaseZap, ruta: "/cargas" },
  { id: "usuarios", area: "admin", nombre: "Usuarios y roles", descripcion: "Altas, roles y restablecimiento de claves", permiso: "admin.usuarios", icon: Users },
  { id: "auditoria", area: "admin", nombre: "Auditoría", descripcion: "Quién hizo qué y cuándo", permiso: "admin.auditoria", icon: History, ruta: "/auditoria" },
];

export const areaById = (id: string) => AREAS.find((a) => a.id === id);

/** Áreas con al menos un módulo permitido, cada una con sus módulos visibles. */
export function areasVisibles(permisos: string[]) {
  return AREAS.map((area) => ({ area, modulos: MODULOS.filter((m) => m.area === area.id && permisos.includes(m.permiso)) })).filter((x) => x.modulos.length > 0);
}

/** A dónde lleva un área: su único módulo disponible o la página del área. */
export function rutaDeArea(area: AreaId, modulos: Modulo[]) {
  return modulos.length === 1 && modulos[0]!.ruta ? modulos[0]!.ruta : `/${area}`;
}

/** Cada módulo dicho como la tarea que resuelve: así aparece en el inicio, la barra y la búsqueda. */
const ACCION: Record<string, string> = {
  yaguara: "Consultar recepciones de Yaguara",
  recepciones: "Consultar recepciones de tiendas",
  existencias: "Ver el inventario de una tienda",
  stock: "Ver stock por departamento",
  reposicion: "Ver el sugerido de reposición",
  detalladas: "Ver ventas detalladas",
  pos: "Medir la efectividad de los POS",
  cashea: "Consultar pagos Cashea",
  compras: "Revisar la reposición de compras",
  precios: "Actualizar precios",
  catalogo: "Armar fichas de productos",
  cierres: "Generar cierres tributarios",
  "estado-sedes": "Revisar el estado de las sedes",
  cargas: "Revisar la carga nocturna",
  usuarios: "Administrar usuarios y roles",
  auditoria: "Revisar la auditoría",
};
export const accion = (m: Modulo) => ACCION[m.id] ?? m.nombre;

/** Una tarea del usuario: el módulo con su área. */
export interface Tarea {
  m: Modulo;
  area: Area;
}

/** Todas las tareas que el usuario puede ver, en el orden de las áreas. */
export function tareasVisibles(permisos: string[]): Tarea[] {
  return areasVisibles(permisos).flatMap(({ area, modulos }) => modulos.map((m) => ({ m, area })));
}

/** A dónde lleva una tarea: su pantalla si ya está disponible; si no, su página de tarea (que explica el estado). */
export const destino = (m: Modulo) => m.ruta ?? `/tarea/${m.id}`;
export const moduloById = (id: string) => MODULOS.find((m) => m.id === id);
