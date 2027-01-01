import cmath
import math


def fp_derivs(c, z, p):
    w, wz, wc, wzz, wzc = z, 1 + 0j, 0j, 0j, 0j
    for _ in range(p):
        n_w = w * w + c
        n_wz = 2 * w * wz
        n_wc = 2 * w * wc + 1
        n_wzz = 2 * (wz * wz + w * wzz)
        n_wzc = 2 * (wc * wz + w * wzc)
        w, wz, wc, wzz, wzc = n_w, n_wz, n_wc, n_wzz, n_wzc
    return w, wz, wc, wzz, wzc


def find_nucleus(c0, max_p=40):
    results = []
    for p in range(2, max_p + 1):
        c = c0
        for _ in range(60):
            z, _, dz, _, _ = fp_derivs(c, 0j, p)
            if abs(z) > 1e10 or abs(dz) < 1e-30:
                break
            step = z / dz
            c -= step
            if abs(step) < 1e-15:
                break
        z, _, _, _, _ = fp_derivs(c, 0j, p)
        if abs(z) < 1e-11:
            # check minimal period
            z2 = 0j
            is_min = True
            for k in range(1, p):
                z2 = z2 * z2 + c
                if abs(z2) < 1e-7:
                    is_min = False
                    break
            if is_min:
                results.append((abs(c - c0), p, c))
    results.sort()
    return results[0] if results else None


def find_boundary_point(c_init, p, mu):
    c, z = c_init, 0j
    for _ in range(60):
        F, Fz, Fc, Fzz, Fzc = fp_derivs(c, z, p)
        g1, g2 = F - z, Fz - mu
        a, b, d, e = Fc, Fz - 1, Fzc, Fzz
        det = a * e - b * d
        if abs(det) < 1e-35:
            return None
        dc = (e * g1 - b * g2) / det
        dz = (-d * g1 + a * g2) / det
        c -= dc
        z -= dz
        if abs(dc) < 1e-15 and abs(dz) < 1e-15:
            break
    F, Fz, _, _, _ = fp_derivs(c, z, p)
    return c if (abs(F - z) < 1e-10 and abs(Fz - mu) < 1e-10) else None


# Candidate regions known for dramatic high-contrast arms/spirals around a crisp minibrot:
seeds = [
    ("P3 Real-axis (bold antenna)", -1.754877666 + 0j, 10),
    ("Spiral Valley (twin arms)", -0.745428 + 0.113009j, 40),
    ("Seahorse Spiral (classic)", -0.743643887 + 0.131825904j, 40),
    ("Elephant Spiral", 0.2817179219 + 0.5771052841j, 20),
    ("Starburst / Scepter", -1.25066 + 0.02012j, 30),
    ("Rabbit P4 (dendrite arms)", -0.156520167 + 1.032247109j, 10),
]

REF_PIVOT = -0.50
REF_ZOOM = 1.28

for name, seed, max_p in seeds:
    found = find_nucleus(seed, max_p)
    if not found:
        print(f"{name}: not found")
        continue
    dist, p, cn = found
    _, _, Fc, Fzz, _ = fp_derivs(cn, 0j, p)
    s = 1.0 / ((Fzz / 2.0) * Fc)
    cusp = find_boundary_point(cn + 0.25 * s, p, 1.0)
    neck = find_boundary_point(cn - 0.75 * s, p, -1.0)
    v = (cusp - neck) if (cusp and neck) else s
    center = (neck if neck else cn - 0.75 * s) + (REF_PIVOT - (-0.75)) * v
    zoom = REF_ZOOM / abs(v)
    ang = (-math.degrees(cmath.phase(v))) % 360.0
    print(f"{name:30s} p={p:2d}  re={center.real:.15f}  im={center.imag:.15f}  zoom={zoom:.2f}  ang={ang:.3f}")
