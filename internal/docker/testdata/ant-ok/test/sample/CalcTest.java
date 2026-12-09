package sample;

public final class CalcTest {
    public static void main(String[] args) {
        int got = Calc.add(2, 3);
        if (got != 5) {
            System.out.println("FAIL addsNumbers: got " + got + ", want 5");
            System.exit(1);
        }
        System.out.println("PASS addsNumbers");
    }
}
