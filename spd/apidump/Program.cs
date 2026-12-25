using System;
using System.Linq;
using System.Reflection;
var asm = typeof(RAMSPDToolkit.SPD.SPDDetector).Assembly;
foreach (var t in asm.GetTypes().Where(t => t.FullName.Contains("Windows.Driver")).OrderBy(t => t.FullName))
{
    Console.WriteLine($"=== {t.FullName} : {t.BaseType?.Name} enum={t.IsEnum}");
    if (t.IsEnum) { Console.WriteLine("  values: " + string.Join(",", Enum.GetNames(t))); continue; }
    foreach (var p in t.GetProperties(BindingFlags.Public|BindingFlags.Instance|BindingFlags.Static|BindingFlags.DeclaredOnly))
        Console.WriteLine($"  prop {p.PropertyType.Name} {p.Name} get={p.CanRead} set={p.CanWrite} static={p.GetMethod?.IsStatic}");
    foreach (var m in t.GetMethods(BindingFlags.Public|BindingFlags.Instance|BindingFlags.Static|BindingFlags.DeclaredOnly).Where(m => !m.IsSpecialName))
        Console.WriteLine($"  meth {(m.IsStatic?"static ":"")}{m.ReturnType.Name} {m.Name}({string.Join(",", m.GetParameters().Select(p => p.ParameterType.Name + " " + p.Name))})");
    foreach (var c in t.GetConstructors())
        Console.WriteLine($"  ctor ({string.Join(",", c.GetParameters().Select(p => p.ParameterType.Name + " " + p.Name))})");
}
