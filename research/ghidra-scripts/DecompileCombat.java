// DecompileCombat.java — decompile the combat resolver functions by VA.
import ghidra.app.script.GhidraScript;
import ghidra.app.decompiler.DecompInterface;
import ghidra.app.decompiler.DecompileResults;
import ghidra.program.model.listing.*;
import ghidra.program.model.address.*;
import java.io.*;
import java.util.*;

public class DecompileCombat extends GhidraScript {

    static final String[][] TARGETS = {
        {"ProcessDamage", "142128b80"},
        {"ProcessDamagePerPipPower", "142128e00"},
        {"ProcessHeal", "142129380"},
        {"ProcessStealHealth", "142129d70"},
        {"ProcessHangingEffect", "142133fb0"},
        {"ProcessStealHangingEffect", "14212c3d0"},
    };

    @Override
    public void run() throws Exception {
        String outDirPath = getScriptArgs().length > 0 ? getScriptArgs()[0] : "/tmp/binanalysis/out";
        File outDir = new File(outDirPath);
        outDir.mkdirs();
        DecompInterface decomp = new DecompInterface();
        decomp.openProgram(currentProgram);

        // queue: function entry VA + label; decompile targets plus one level of
        // internal callees in the resolver range.
        LinkedHashMap<String, String> queue = new LinkedHashMap<>();
        for (String[] t : TARGETS) queue.put(t[1], t[0]);

        HashSet<String> done = new HashSet<>();
        int count = 0;
        while (!queue.isEmpty() && count < 60) {
            Map.Entry<String, String> e = queue.entrySet().iterator().next();
            String va = e.getKey();
            String label = e.getValue();
            queue.remove(va);
            if (done.contains(va)) continue;
            done.add(va);
            count++;
            Address addr = toAddr(va);
            Function f = getFunctionAt(addr);
            if (f == null) f = getFunctionContaining(addr);
            if (f == null) { println("no function at " + va); continue; }
            DecompileResults r = decomp.decompileFunction(f, 240, monitor);
            String fname = label + "__" + f.getEntryPoint() + ".c";
            PrintWriter w = new PrintWriter(new FileWriter(new File(outDir, fname)));
            w.println("// " + label + " fn " + f.getName() + " @ " + f.getEntryPoint()
                + " size " + (f.getBody().getNumAddresses()));
            if (r.decompileCompleted()) {
                w.println(r.getDecompiledFunction().getC());
            } else {
                w.println("// DECOMPILE FAILED: " + r.getErrorMessage());
            }
            w.close();
            println("decompiled " + fname);
            // enqueue direct callees of the primary targets only (depth 1),
            // so we can follow the modifier helpers they use.
            if (count <= TARGETS.length) {
                for (Function callee : f.getCalledFunctions(monitor)) {
                    String ep = callee.getEntryPoint().toString();
                    if (!done.contains(ep) && ep.startsWith("0x")) {
                        String hex = ep.substring(2);
                        // only follow callees in the nearby resolver range to limit scope
                        long v = Long.parseLong(hex, 16);
                        if (v >= 0x142100000L && v <= 0x142150000L) {
                            queue.put(hex, "callee_of_" + label);
                        }
                    }
                }
            }
        }
        decomp.dispose();
        println("DecompileCombat done -> " + outDir.getAbsolutePath());
    }
}
