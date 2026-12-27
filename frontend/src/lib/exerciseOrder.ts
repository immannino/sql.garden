import type { CanvasNode, ExerciseNode } from '../stores/schema'

/** A canvas's exercises in the order to work them: along nextId, else top to bottom. */
export function orderedExercises(nodes: CanvasNode[]): ExerciseNode[] {
  const all = nodes.filter((n): n is ExerciseNode => n.kind === 'exercise')
    .sort((a, b) => a.y - b.y || a.x - b.x)
  const byId = new Map(all.map((n) => [n.id, n]))
  const linked = new Set(all.map((n) => n.nextId))
  const ordered = new Set<ExerciseNode>()
  const follow = (node: ExerciseNode | undefined) => {
    for (; node && !ordered.has(node); node = byId.get(node.nextId ?? '')) ordered.add(node)
  }
  all.filter((n) => !linked.has(n.id)).forEach(follow)
  all.forEach(follow) // loops have no head
  return [...ordered]
}
