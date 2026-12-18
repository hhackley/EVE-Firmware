// ES 3.0. Same idle geometry as movingShells and orbFill, in local pixels.
uniform highp sampler2D tex;
uniform mat4 tm;
in vec2 uv;
out vec4 frag_color;
const vec2 sizePx = vec2(778.,906.);
vec4 sampleAt(vec2 p) { return texture(tex,(p+.5)/sizePx); }
void main() {
    vec2 p = uv - .5;
    float phase = tm[0].x;
    float lift = tm[0].y;
    vec3 rgb = sampleAt(p + vec2(579.,567.)).rgb;
    for (int i=0; i<3; ++i) {
        float k=float(i);
        float t=phase*(11.+4.*k)+2.1*k;
        float wave=phase*(17.-3.*k)+k;
        float cx=(6.5+3.5*k)*sin(t);
        float cy=3.*sin(phase*19.)+(4.+2.5*k)*cos(t+.35*sin(wave));
        float scale=min(.956+.045*tm[0].w+.018*k+(.022+.007*k)*sin(wave+.7),(174.-abs(cy))/158.);
        float h=p.y-cy;
        float mid=cx+(5.+1.25*k)*sin(h*.027+wave);
        float w=scale+(.028+.01*k)*sin(h*.032-t);
        float limit=(186.-abs(mid))/(179.-14.*k);
        float overlap=max(0.,.08-abs(w-limit));
        w=min(w,limit)-overlap*overlap/.32;
        vec2 q=vec2((p.x-mid)/w,h/scale)+194.;
        vec4 shell=sampleAt(clamp(q,0.,388.)+389.*vec2(i%2,i/2));
        if(all(greaterThanEqual(q,vec2(0.))) && all(lessThan(q,vec2(388.))))
            rgb=shell.rgb+rgb*(1.-shell.a);
    }
    p.y-=lift;
    for(int i=0;i<2;++i){
        float a=phase*9.+.55*sin(phase*5.)+float(i)*(3.14159265+.38*sin(phase*13.));
        vec2 d=p-round(vec2((2.*float(i)-1.)*34.-21.*cos(a),30.*sin(a)));
        float f=max(0.,1.-dot(d,d)/(86.*86.));
        vec3 tint=i==0?vec3(145,226,255):vec3(255,180,238);
        rgb=mix(rgb,tint/255.,f*f*(44.+110.*tm[0].w)/256.);
    }
    if(tm[0].z>1.5){frag_color=vec4(rgb,1.);return;}
    vec4 icon=sampleAt(clamp(p+64.,0.,127.)+vec2(128.*tm[0].z,778.));
    frag_color=vec4(icon.rgb+rgb*(1.-icon.a),1.);
}
