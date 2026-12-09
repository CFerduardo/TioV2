import * as DialogPrimitive from "@radix-ui/react-dialog";
import { CommandPalette, type CommandItem } from "@/components/arc/command-palette/command-palette";

/** La paleta como única superficie: el campo de búsqueda es lo primero que se ve. */
export function CommandDialog({ open, onOpenChange, items, onSelect }: { open: boolean; onOpenChange: (o: boolean) => void; items: CommandItem[]; onSelect: (item: CommandItem) => void }) {
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/30 backdrop-blur-[2px]" />
        <DialogPrimitive.Content aria-describedby={undefined} className="fixed top-[14vh] left-1/2 z-50 w-[min(36rem,calc(100vw-2rem))] -translate-x-1/2 outline-none">
          <DialogPrimitive.Title className="sr-only">Buscar o ir a</DialogPrimitive.Title>
          <CommandPalette items={items} placeholder="Buscar módulo o acción" label="Comandos" onSelect={onSelect} onClose={() => onOpenChange(false)} autoFocus />
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}
