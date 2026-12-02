using Xunit;

namespace Sample;

public class CalcTests
{
    [Fact]
    public void AddsNumbers()
    {
        Assert.Equal(5, Calc.Add(2, 3));
    }
}
