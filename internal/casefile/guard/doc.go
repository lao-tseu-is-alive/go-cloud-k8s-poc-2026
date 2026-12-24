// Package guard holds the rule of the case domain that the domains below it
// must apply (GLD-117): a closed case is frozen (EnsureOpenCaseTx). It sits at
// the guard rank of the layer test, under timeline, task, circulation,
// proposal, portal and lettertemplate, which apply it (casefile itself imports timeline, task
// and circulation, so they cannot import casefile); the rule stays owned by the
// case domain instead of core.
package guard
