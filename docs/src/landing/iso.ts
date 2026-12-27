// Isometric drawing for the landing page. x runs down to the right, y down to the left, z up.
// Everything is drawn while the site is built; the page only moves finished groups.
export const U = 100; // one unit, in SVG user units
const C = Math.sqrt(3) / 2;

const r = (n: number) => Math.round(n * 10) / 10;
export const at = (x: number, y: number, z = 0): [number, number] => [r((x - y) * C * U), r(((x + y) / 2 - z) * U)];
const poly = (...points: [number, number, number][]) => points.map((p) => at(...p).join(',')).join(' ');

export interface Block { x: number; y: number; z?: number; w?: number; d?: number; h?: number }

/** The three visible faces of a block. */
export const faces = ({ x, y, z = 0, w = 1, d = 1, h = 1 }: Block) => {
  const X = x + w, Y = y + d, Z = z + h;
  return {
    top: poly([x, y, Z], [X, y, Z], [X, Y, Z], [x, Y, Z]),
    left: poly([x, Y, Z], [X, Y, Z], [X, Y, z], [x, Y, z]),
    right: poly([X, y, Z], [X, Y, Z], [X, Y, z], [X, y, z]),
  };
};

/** Lays text on a plane. The text starts at the given corner of the plane. */
export const onLeft = (x: number, y: number, z: number) => `matrix(${r4(C)} .5 0 1 ${at(x, y, z).join(' ')})`;
export const onRight = (x: number, y: number, z: number) => `matrix(${r4(C)} -.5 0 1 ${at(x, y, z).join(' ')})`;
export const onTop = (x: number, y: number, z = 0) => `matrix(${r4(C)} .5 ${-r4(C)} .5 ${at(x, y, z).join(' ')})`;
const r4 = (n: number) => Math.round(n * 1e4) / 1e4;
