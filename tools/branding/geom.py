# Forge mark geometry on a 100 x 100 grid (y down). Single source for the in-app vector logo and the icon files.
def cub(p0,p1,p2,p3,n=14):
    out=[]
    for i in range(1,n+1):
        t=i/n; m=1-t
        out.append((m**3*p0[0]+3*m*m*t*p1[0]+3*m*t*t*p2[0]+t**3*p3[0],
                    m**3*p0[1]+3*m*m*t*p1[1]+3*m*t*t*p2[1]+t**3*p3[1]))
    return out

# the F (stem, two slanted arms, chamfered corner)
F=[(18,0),(100,0),(80,20),(24,20),(24,42),(34,32),(86,32),(68,50),(32,50),(24,58),(24,94),(0,78),(0,18)]

# the anvil: face with a horn pointing at the spark, a waist and a base
def anvil():
    pts=[(30,66),(88,66)]
    pts+=cub((88,66),(82,71),(71,72),(62,75))
    pts+=cub((62,75),(60,82),(59,86),(58,90))
    pts+=cub((58,90),(58,95),(62,98),(66,100))
    pts+=[(30,100)]
    pts+=cub((30,100),(34,98),(38,95),(38,90))
    pts+=[(38,76),(30,76)]
    return pts
def spark(cx,cy,r,w=0.28):
    a=r; b=r*w
    return [(cx,cy-a),(cx+b,cy-b),(cx+a,cy),(cx+b,cy+b),(cx,cy+a),(cx-b,cy+b),(cx-a,cy),(cx-b,cy-b)]
SPARK=spark(82,54,8)
